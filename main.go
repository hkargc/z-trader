//go:build windows && amd64

//go:generate goversioninfo -manifest=main.manifest
/*
- 项目名称：Z-Trader
- 文件名称：main.go
- 代码生成：Gemini (AI 助手)
- 创建日期：2026年9月1日
 *
- 功能说明：
-   本代码文件由 Gemini 辅助生成与优化。仿照 PHP + Swoole 风格。
-   作为 Z-Trader 系统的主入口文件，负责程序的初始化与核心逻辑调度。
-   提供本地 HTTP 静态托管、HTTP 反向代理、WebSocket 双向透传代理、
-   带 TTL 的内存键值缓存、SQLite 成交记录存储，以及 Windows DLL 系统信息采集。
 *
- 版权声明：
-   Copyright (c) 2026 cipuji.com 保留所有权利。
*/

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/coder/websocket"
	_ "modernc.org/sqlite" // 纯 Go 实现的 SQLite 驱动（无需 CGO），通过下划线匿名导入注册驱动
)

// --- 全局常量配置 ---
const (
	ListenAddr      = "127.0.0.1:10086" // 本地监听地址与端口（仅本机可访问，降低暴露面）
	MaxPostBodySize = 16 << 20          // POST 请求体上限：16 * 2^20 = 16MB，防止超大包打爆内存
)

// ============================================================================
// 事件总线底座：Request / Response / Frame / Server
// 排查提示：HTTP 状态码异常看 EventResponse；WS 断连/收不到帧看 EventServer.serveWebSocketLoop
// ============================================================================

// EventRequest 对标准库 *http.Request 的轻量包装，提供更顺手的读取方法。
type EventRequest struct {
	Raw *http.Request // 底层 Go 标准库请求对象
}

// Method 返回大写 HTTP 方法（如 GET、POST、OPTIONS）。
func (r *EventRequest) Method() string {
	return strings.ToUpper(r.Raw.Method)
}

// Path 返回请求路径（不含查询参数 ?a=1）。
func (r *EventRequest) Path() string {
	return r.Raw.URL.Path
}

// Header 读取指定请求头的值（大小写不敏感）。
func (r *EventRequest) Header(key string) string {
	return r.Raw.Header.Get(key)
}

// IsWebSocket 判断客户端是否请求把 HTTP 连接升级为 WebSocket。
func (r *EventRequest) IsWebSocket() bool {
	return strings.EqualFold(r.Header("Upgrade"), "websocket")
}

// RawContent 一次性读取完整请求体字节；注意 Body 通常是流，只能读一次。
func (r *EventRequest) RawContent() ([]byte, error) {
	return io.ReadAll(r.Raw.Body)
}

// EventResponse 包装 http.ResponseWriter，并记录状态码与是否已写响应头。
// 注意：在 Go 的 net/http 中，一旦 WriteHeader 或首次 Write 执行，后续再改 Header/Status 会失效。
type EventResponse struct {
	Raw         http.ResponseWriter
	statusCode  int  // 待写入的 HTTP 状态码，默认 200
	wroteHeader bool // 防止重复调用 WriteHeader 触发警告或错误
}

// NewEventResponse 创建响应包装器，默认状态码为 200 OK。
func NewEventResponse(w http.ResponseWriter) *EventResponse {
	return &EventResponse{
		Raw:        w,
		statusCode: http.StatusOK,
	}
}

// Header 设置单个响应头（同名覆盖）。
func (res *EventResponse) Header(key, val string) {
	res.Raw.Header().Set(key, val)
}

// Status 暂存响应状态码，实际发包在 writeStatusOnce 时发生。
func (res *EventResponse) Status(code int) {
	res.statusCode = code
}

// writeStatusOnce 确保响应头只写一次。
func (res *EventResponse) writeStatusOnce() {
	if !res.wroteHeader {
		res.Raw.WriteHeader(res.statusCode)
		res.wroteHeader = true
	}
}

// End 结束响应并可选写入文本正文。
func (res *EventResponse) End(body ...string) {
	res.writeStatusOnce()
	if len(body) > 0 && body[0] != "" {
		_, _ = io.WriteString(res.Raw, body[0])
	}
}

// JSON 将 payload 序列化为 JSON 返回；可选传第二个参数覆盖 HTTP 状态码。
func (res *EventResponse) JSON(payload interface{}, status ...int) {
	if len(status) > 0 {
		res.statusCode = status[0]
	}
	res.Header("Content-Type", "application/json")
	res.writeStatusOnce()
	_ = json.NewEncoder(res.Raw).Encode(payload)
}

// SendFile 将静态文件请求交给 fileServer 处理（如 docs 目录下的前端资源）。
func (res *EventResponse) SendFile(req *EventRequest, fileServer http.Handler) {
	if res.wroteHeader {
		return
	}
	res.wroteHeader = true
	fileServer.ServeHTTP(res.Raw, req.Raw)
}

// EventFrame 表示一条收到的 WebSocket 消息帧。
type EventFrame struct {
	Fd     int                   // 服务端分配的连接编号（会话 ID）
	Opcode websocket.MessageType // 帧类型（文本 / 二进制）
	Data   []byte                // 帧负载字节
}

// EventServer 统一承载 HTTP 服务、WebSocket 会话表（wsHub）与回调钩子。
type EventServer struct {
	addr string

	// 事件回调钩子（由 main 中注册）
	onStart   func(srv *EventServer)
	onRequest func(req *EventRequest, res *EventResponse)
	onOpen    func(srv *EventServer, req *EventRequest, res *EventResponse) (*websocket.Conn, error)
	onMessage func(srv *EventServer, frame *EventFrame)
	onClose   func(srv *EventServer, fd int)

	mu       sync.RWMutex       // 保护 nextFd 与 wsHub 的并发读写（多 goroutine 安全）
	nextFd   int                // 自增连接号生成器
	wsHub    map[int]*WsSession // 当前在线的 WebSocket 会话表：fd -> session
	httpCli  *http.Client       // 复用的 HTTP 代理客户端（带超时）
	fileServ http.Handler       // 静态文件处理器
}

// NewEventServer 初始化服务端实例与默认静态目录（可执行文件同级的 docs）。
func NewEventServer(addr string) *EventServer {
	return &EventServer{
		addr:  addr,
		wsHub: make(map[int]*WsSession),
		httpCli: &http.Client{
			Timeout: 30 * time.Second, // 代理上游请求超时，避免挂死
		},
		fileServ: http.FileServer(http.Dir(realpath("docs"))),
	}
}

func (s *EventServer) OnStart(fn func(srv *EventServer))                        { s.onStart = fn }
func (s *EventServer) OnRequest(fn func(req *EventRequest, res *EventResponse)) { s.onRequest = fn }
func (s *EventServer) OnOpen(fn func(srv *EventServer, req *EventRequest, res *EventResponse) (*websocket.Conn, error)) {
	s.onOpen = fn
}
func (s *EventServer) OnMessage(fn func(srv *EventServer, frame *EventFrame)) { s.onMessage = fn }
func (s *EventServer) OnClose(fn func(srv *EventServer, fd int))              { s.onClose = fn }

func (s *EventServer) allocFd() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextFd++
	return s.nextFd
}

func (s *EventServer) registerSession(fd int, sess *WsSession) {
	s.mu.Lock()
	s.wsHub[fd] = sess
	s.mu.Unlock()
}

func (s *EventServer) getSession(fd int) (*WsSession, bool) {
	s.mu.RLock()
	sess, ok := s.wsHub[fd]
	s.mu.RUnlock()
	return sess, ok
}

func (s *EventServer) removeSession(fd int) {
	s.mu.Lock()
	delete(s.wsHub, fd)
	s.mu.Unlock()
}

// Start 启动 HTTP/WebSocket 监听循环（阻塞直到出错退出）。
func (s *EventServer) Start() error {
	if s.onStart != nil {
		s.onStart(s)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		req := &EventRequest{Raw: r}
		res := NewEventResponse(w)

		// 统一先挂 CORS 与安全响应头，避免前端跨域报错
		applySecurityAndCORS(res)

		// 0. 浏览器跨域预检请求直接 200 放行
		if req.Method() == http.MethodOptions {
			res.Status(http.StatusOK)
			res.End()
			return
		}

		// 1. WebSocket 握手升级；成功后进入独立读循环
		if req.IsWebSocket() && s.onOpen != nil {
			conn, err := s.onOpen(s, req, res)
			if err != nil {
				fmt.Printf("[WS ERROR] Accept failed: %v\n", err)
				return
			}
			s.serveWebSocketLoop(req.Raw.Context(), conn)
			return
		}

		// 2. 普通 HTTP 请求交给业务回调分发
		if s.onRequest != nil {
			s.onRequest(req, res)
		}
	})

	return http.ListenAndServe(s.addr, mux)
}

// serveWebSocketLoop 为单条客户端 WS 连接维护生命周期：注册 -> 循环读帧 -> 退出清理。
func (s *EventServer) serveWebSocketLoop(clientCtx context.Context, conn *websocket.Conn) {
	fd := s.allocFd()
	sess := NewWsSession(fd, clientCtx, conn)
	s.registerSession(fd, sess)
	conn.SetReadLimit(8 << 20) // 单帧最大 8MB，防异常大帧

	// defer 保证无论正常断开还是读报错，都会释放上游连接并从 wsHub 移除
	defer func() {
		sess.CloseAll()
		s.removeSession(fd)
		if s.onClose != nil {
			s.onClose(s, fd)
		}
		_ = conn.Close(websocket.StatusNormalClosure, "handler exit")
	}()

	for {
		msgType, data, err := conn.Read(clientCtx)
		if err != nil {
			break // 客户端断开、超时或上下文取消
		}
		if s.onMessage != nil {
			s.onMessage(s, &EventFrame{
				Fd:     fd,
				Opcode: msgType,
				Data:   data,
			})
		}
	}
}

// ============================================================================
// 弱类型标量转换助手（兼容 JSON 里可能出现的字符串/数字/nil 混用）
// ============================================================================

func trim(v interface{}) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case json.Number:
		return strings.TrimSpace(val.String())
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return ""
		}
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case float32:
		f := float64(val)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return ""
		}
		if f == float64(int64(f)) {
			return strconv.FormatInt(int64(f), 10)
		}
		return strconv.FormatFloat(f, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case int32:
		return strconv.FormatInt(int64(val), 10)
	case int64:
		return strconv.FormatInt(val, 10)
	case uint64:
		return strconv.FormatUint(val, 10)
	case bool:
		return strconv.FormatBool(val)
	default:
		return strings.TrimSpace(fmt.Sprint(val))
	}
}

func floatval(v interface{}) float64 {
	if v == nil {
		return 0
	}
	var f float64
	switch val := v.(type) {
	case float64:
		f = val
	case float32:
		f = float64(val)
	case int:
		f = float64(val)
	case int32:
		f = float64(val)
	case int64:
		f = float64(val)
	case uint64:
		f = float64(val)
	case bool:
		if val {
			f = 1
		}
	case json.Number:
		parsed, err := val.Float64()
		if err != nil {
			return 0
		}
		f = parsed
	case string:
		s := strings.TrimSpace(val)
		if s == "" {
			return 0
		}
		parsed, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0
		}
		f = parsed
	default:
		return 0
	}
	// NaN / Inf 写入 SQLite 或 JSON 容易出错，统一兜底为 0
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

func intval(v interface{}) int64 {
	if v == nil {
		return 0
	}

	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case int32:
		return int64(val)
	case uint64:
		if val > math.MaxInt64 {
			return math.MaxInt64
		}
		return int64(val)
	case bool:
		if val {
			return 1
		}
		return 0
	case json.Number:
		if n, err := val.Int64(); err == nil {
			return n
		}
		if f, err := val.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return int64(f)
		}
		return 0
	case string:
		raw_val := strings.TrimSpace(val)
		if raw_val == "" {
			return 0
		}
		if n, err := strconv.ParseInt(raw_val, 10, 64); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(raw_val, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return int64(f)
		}
		return 0
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return 0
		}
		return int64(val)
	default:
		return 0
	}
}

// realpath 将相对路径解析为“当前可执行文件所在目录”下的绝对路径，
// 这样双击 exe 或从别的目录启动时都能正确找到 docs / libs / database。
func realpath(path string) string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		return filepath.Join(filepath.Dir(exe), path)
	}
	abs, _ := filepath.Abs(".")
	return filepath.Join(abs, path)
}

// ============================================================================
// 业务组件 1：内存 KV（带 TTL）
// 排查提示：SetKey/GetKey 异常先看 key 是否为空、expire 单位是否为秒
// ============================================================================

type kvEntry struct {
	value     string
	expiresAt time.Time // 零值表示永不过期
}

type MemoryKV struct {
	mu    sync.RWMutex
	items map[string]kvEntry
}

func NewMemoryKV() *MemoryKV {
	return &MemoryKV{items: make(map[string]kvEntry)}
}

func (k *MemoryKV) Set(key, value string, ttl time.Duration) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.items == nil {
		k.items = make(map[string]kvEntry)
	}
	var exp time.Time
	if ttl > 0 {
		exp = time.Now().Add(ttl)
	}
	k.items[key] = kvEntry{value: value, expiresAt: exp}
}

func (k *MemoryKV) Get(key string) (string, bool) {
	k.mu.RLock()
	entry, ok := k.items[key]
	k.mu.RUnlock()
	if !ok {
		return "", false
	}
	// 惰性过期淘汰：读取时若已过期，升级为写锁二次确认后再删除
	if !entry.expiresAt.IsZero() && time.Now().After(entry.expiresAt) {
		k.mu.Lock()
		if cur, exists := k.items[key]; exists && !cur.expiresAt.IsZero() && time.Now().After(cur.expiresAt) {
			delete(k.items, key)
		}
		k.mu.Unlock()
		return "", false
	}
	return entry.value, true
}

// ============================================================================
// 业务组件 2：Windows DLL 桥接（MAC + CTP_GetSystemInfo + 控制台标题）
// 排查提示：看到 [DEBUG] DLL logic failed 或找不到 DLL，检查 libs/WinDataCollect64.dll 是否为 64 位且与 exe 同架构
// ============================================================================

var (
	kernel32DLL      = syscall.NewLazyDLL("kernel32.dll")
	setConsoleTitleW = kernel32DLL.NewProc("SetConsoleTitleW")
)

type WinBridge struct {
	dll          *syscall.LazyDLL
	getSysInfoFn *syscall.LazyProc
}

func NewWinBridge() *WinBridge {
	dll := syscall.NewLazyDLL(realpath("libs/WinDataCollect64.dll"))
	return &WinBridge{
		dll: dll,
		// C++ 修饰后的导出符号名，对应 CTP_GetSystemInfo(char*, int&)
		getSysInfoFn: dll.NewProc("?CTP_GetSystemInfo@@YAHPEADAEAH@Z"),
	}
}

func (w *WinBridge) SetConsoleTitle(title string) {
	if ptr, err := syscall.UTF16PtrFromString(title); err == nil {
		_, _, _ = setConsoleTitleW.Call(uintptr(unsafe.Pointer(ptr)))
	}
}

// GetSystemInfo 返回本机首选网卡 MAC 与 Base64 编码的 CTP 终端采集信息。
func (w *WinBridge) GetSystemInfo() (string, string) {
	macAddr := "00:00:00:00:00:00"
	interfaces, err := net.Interfaces()
	if err != nil {
		fmt.Printf("[DEBUG] Net interfaces error: %v\n", err)
	}
	// 按网卡索引排序，保证多网卡环境下选出顺序稳定
	sort.Slice(interfaces, func(i, j int) bool {
		return interfaces[i].Index < interfaces[j].Index
	})
	for _, inter := range interfaces {
		if (inter.Flags&net.FlagUp != 0) && (inter.Flags&net.FlagLoopback == 0) && len(inter.HardwareAddr) == 6 {
			macAddr = inter.HardwareAddr.String()
			fmt.Printf("[DEBUG] Found active MAC: %s (Interface: %s)\n", macAddr, inter.Name)
			break
		}
	}

	// 准备输出缓冲区并传引用长度给 DLL；unsafe.Pointer 仅在本次同步调用期间有效
	buf := make([]byte, 512)
	length := int32(len(buf))
	pBuf := uintptr(unsafe.Pointer(&buf[0]))
	pLen := uintptr(unsafe.Pointer(&length))

	ret, _, _ := w.getSysInfoFn.Call(pBuf, pLen)

	sysInfo := ""
	if ret == 0 {
		if length > 0 && int(length) <= len(buf) {
			rawData := buf[:length]
			// 去掉 C 字符串末尾可能的 '\0' 再做 Base64，避免解码后多出空字节
			if len(rawData) > 0 && rawData[len(rawData)-1] == 0 {
				rawData = rawData[:len(rawData)-1]
			}
			sysInfo = base64.StdEncoding.EncodeToString(rawData)
			preview := sysInfo
			if len(preview) > 30 {
				preview = preview[:30] + "..."
			}
			fmt.Printf("[DEBUG] Encoded SysInfo: %s\n", preview)
		} else {
			fmt.Printf("[DEBUG] Warning: DLL returned invalid length: %d\n", length)
		}
	} else {
		fmt.Printf("[DEBUG] DLL logic failed with ret: %d\n", ret)
	}

	return macAddr, sysInfo
}

// ============================================================================
// 业务组件 3：SQLite 成交存储（单写串行 + WAL + 事务回滚保护）
// 排查提示：[DB ERROR] 报错时重点看 database/main.db 权限、磁盘空间及 trade_date_time 字段类型
// ============================================================================

type FillStore struct {
	mu sync.Mutex // 串行化 SaveFills/GetFills 与懒初始化，降低锁争用下的 SQLITE_BUSY 风险
	db *sql.DB
}

func NewFillStore() *FillStore {
	return &FillStore{}
}

func (s *FillStore) conn() (*sql.DB, error) {
	if s.db != nil {
		return s.db, nil
	}

	dbPath := realpath("database/main.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, err
	}

	// WAL 模式提升并发读性能；busy_timeout 10s 缓解瞬时锁等待
	dsn := fmt.Sprintf(
		"file:%s?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)",
		filepath.ToSlash(dbPath),
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS fills (
		trade_id TEXT PRIMARY KEY,
		order_id TEXT,
		exchange_trade_id TEXT,
		exchange_id TEXT,
		instrument_id TEXT,
		direction TEXT,
		offset TEXT,
		price REAL,
		volume INTEGER,
		trade_date_time INTEGER,
		commission REAL,
		hedge_flag TEXT,
		seqno INTEGER,
		user_id TEXT
	)`); err != nil {
		_ = db.Close()
		fmt.Printf("[DB ERROR] CREATE TABLE failed: %v\n", err)
		return nil, err
	}

	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS trade_date_time ON fills (trade_date_time)`); err != nil {
		_ = db.Close()
		fmt.Printf("[DB ERROR] CREATE INDEX failed: %v\n", err)
		return nil, err
	}

	s.db = db
	return s.db, nil
}

// SaveFills 批量写入成交记录（按 trade_id 幂等去重），返回本次通过校验的记录列表。
func (s *FillStore) SaveFills(rawData interface{}) []map[string]interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()

	fills := []map[string]interface{}{}
	rows, ok := rawData.([]interface{})
	if !ok {
		return fills
	}

	db, err := s.conn()
	if err != nil {
		fmt.Printf("[DB ERROR] getDB failed: %v\n", err)
		return fills
	}

	tx, err := db.Begin()
	if err != nil {
		fmt.Printf("[DB ERROR] Begin failed: %v\n", err)
		return fills
	}
	// Commit 之后再调 Rollback 在 database/sql 中是安全空操作，可兜底未提交路径
	defer func() { _ = tx.Rollback() }()

	for _, item := range rows {
		row, ok := item.(map[string]interface{})
		if !ok || row["trade_id"] == nil || trim(row["trade_id"]) == "" {
			continue
		}

		_, err := tx.Exec(`INSERT OR IGNORE INTO fills (
			trade_id, order_id, exchange_trade_id, exchange_id,
			instrument_id, direction, offset, price, volume, trade_date_time,
			commission, hedge_flag, seqno, user_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			trim(row["trade_id"]),
			trim(row["order_id"]),
			trim(row["exchange_trade_id"]),
			trim(row["exchange_id"]),
			trim(row["instrument_id"]),
			trim(row["direction"]),
			trim(row["offset"]),
			floatval(row["price"]),
			intval(row["volume"]),
			intval(row["trade_date_time"]),
			floatval(row["commission"]),
			trim(row["hedge_flag"]),
			intval(row["seqno"]),
			trim(row["user_id"]),
		)
		if err != nil {
			fmt.Printf("[DB ERROR] INSERT failed: %v\n", err)
			continue
		}
		fills = append(fills, row)
	}

	if err := tx.Commit(); err != nil {
		fmt.Printf("[DB ERROR] tx.Commit failed: %v\n", err)
		return []map[string]interface{}{}
	}
	return fills
}

// GetFills 按可选的秒级时间戳区间（beginTime / endTime）查询成交记录。
func (s *FillStore) GetFills(rawData interface{}) []map[string]interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()

	fills := []map[string]interface{}{}
	db, err := s.conn()
	if err != nil {
		fmt.Printf("[DB ERROR] getDB failed: %v\n", err)
		return fills
	}

	conds := []string{"1=1"}
	args := []interface{}{}
	if params, ok := rawData.(map[string]interface{}); ok && params != nil {
		// 库内 trade_date_time 为纳秒时间戳，入参按秒换算
		if beginTime := intval(params["beginTime"]); beginTime > 0 {
			conds = append(conds, "trade_date_time >= ?")
			args = append(args, beginTime*1000000000)
		}
		if endTime := intval(params["endTime"]); endTime > 0 {
			conds = append(conds, "trade_date_time <= ?")
			args = append(args, endTime*1000000000)
		}
	}

	query := fmt.Sprintf(`SELECT
		trade_id, order_id, exchange_trade_id, exchange_id,
		instrument_id, direction, offset, price, volume, trade_date_time,
		commission, hedge_flag, seqno, user_id
	FROM fills WHERE %s ORDER BY trade_date_time ASC`, strings.Join(conds, " AND "))

	rows, err := db.Query(query, args...)
	if err != nil {
		fmt.Printf("[DB ERROR] SELECT fills failed: %v\n", err)
		return fills
	}
	defer rows.Close()

	for rows.Next() {
		var (
			trade_id, order_id, exchange_trade_id, exchange_id, instrument_id, direction, offset, hedge_flag, user_id sql.NullString
			price, commission                                                                                         sql.NullFloat64
			volume, trade_date_time, seqno                                                                            sql.NullInt64
		)
		if err := rows.Scan(
			&trade_id, &order_id, &exchange_trade_id, &exchange_id, &instrument_id, &direction, &offset,
			&price, &volume, &trade_date_time, &commission, &hedge_flag, &seqno, &user_id,
		); err != nil {
			fmt.Printf("[DB ERROR] Scan fill failed: %v\n", err)
			continue
		}
		fills = append(fills, map[string]interface{}{
			"trade_id":          trade_id.String,
			"order_id":          order_id.String,
			"exchange_trade_id": exchange_trade_id.String,
			"exchange_id":       exchange_id.String,
			"instrument_id":     instrument_id.String,
			"direction":         direction.String,
			"offset":            offset.String,
			"price":             price.Float64,
			"volume":            volume.Int64,
			"trade_date_time":   trade_date_time.Int64,
			"commission":        commission.Float64,
			"hedge_flag":        hedge_flag.String,
			"seqno":             seqno.Int64,
			"user_id":           user_id.String,
		})
	}
	return fills
}

// ============================================================================
// 业务组件 4：WebSocket 双向代理会话（串行重连 + 世代隔离 + 失败回推）
// 排查提示：重连串扰/误关客户端看 gen（世代号）；拨号失败看 [WS ERROR] Dial remote failed
// ============================================================================

// targetLink 代表某一次拨号建立的上游连接及其生命周期控制句柄。
type targetLink struct {
	gen    uint64             // 递增世代号，用于防止旧连接退出时误删新连接
	conn   *websocket.Conn    // 上游 WebSocket 连接
	ctx    context.Context    // 该上游连接的上下文
	cancel context.CancelFunc // 取消上游读循环的句柄
}

// WsSession 维护“单个客户端连接 <-> 当前激活的上游连接”的双向转发。
type WsSession struct {
	fd        int
	clientCtx context.Context
	client    *websocket.Conn

	// 多把互斥锁分工，避免死锁并保证并发写帧安全：
	// muDial：串行化重连/拨号；muTarget：保护 current 指针与 connGen；
	// muClient / muRemote：同一时刻各自只允许一个 goroutine 写底层连接。
	muDial   sync.Mutex
	muTarget sync.Mutex
	muClient sync.Mutex
	muRemote sync.Mutex

	current *targetLink
	connGen uint64
}

func NewWsSession(fd int, ctx context.Context, client *websocket.Conn) *WsSession {
	return &WsSession{
		fd:        fd,
		clientCtx: ctx,
		client:    client,
	}
}

func (ws *WsSession) writeClient(msgType websocket.MessageType, data []byte) error {
	wCtx, cancel := context.WithTimeout(ws.clientCtx, 10*time.Second)
	defer cancel()
	ws.muClient.Lock()
	defer ws.muClient.Unlock()
	return ws.client.Write(wCtx, msgType, data)
}

func (ws *WsSession) writeRemote(ctx context.Context, remote *websocket.Conn, msgType websocket.MessageType, data []byte) error {
	wCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ws.muRemote.Lock()
	defer ws.muRemote.Unlock()
	return remote.Write(wCtx, msgType, data)
}

func (ws *WsSession) getCurrentLink() *targetLink {
	ws.muTarget.Lock()
	defer ws.muTarget.Unlock()
	return ws.current
}

// clearLinkIfMatch 仅当 current 仍是指定的 (gen, remote) 时才摘除，避免旧协程误清重连后的新链路。
func (ws *WsSession) clearLinkIfMatch(gen uint64, remote *websocket.Conn) (*targetLink, bool) {
	ws.muTarget.Lock()
	defer ws.muTarget.Unlock()
	if ws.current == nil || ws.current.gen != gen || ws.current.conn != remote {
		return nil, false
	}
	old := ws.current
	ws.current = nil
	return old, true
}

// CloseAll 关闭当前会话持有的上游连接（客户端断开时调用）。
func (ws *WsSession) CloseAll() {
	ws.muDial.Lock()
	defer ws.muDial.Unlock()

	ws.muTarget.Lock()
	old := ws.current
	ws.current = nil
	ws.muTarget.Unlock()

	if old != nil {
		if old.cancel != nil {
			old.cancel()
		}
		if old.conn != nil {
			_ = old.conn.Close(websocket.StatusNormalClosure, "client disconnected")
		}
	}
}

// DialAndRelay 拨号连接目标 WebSocket，切换为当前链路，并启动“上游 -> 客户端”转发协程。
func (ws *WsSession) DialAndRelay(targetUri string, headers map[string]interface{}) error {
	ws.muDial.Lock()
	defer ws.muDial.Unlock()

	if ws.clientCtx.Err() != nil {
		return ws.clientCtx.Err()
	}

	fmt.Printf("[DEBUG] Dialing Target: %s\n", targetUri)

	dialOpts := &websocket.DialOptions{
		HTTPHeader:      make(http.Header),
		CompressionMode: websocket.CompressionContextTakeover,
	}
	for k, v := range headers {
		dialOpts.HTTPHeader.Set(k, fmt.Sprintf("%v", v))
	}
	// 部分行情/交易网关会校验 Origin，未显式传入时按目标地址推导
	if dialOpts.HTTPHeader.Get("Origin") == "" {
		if u, err := url.Parse(targetUri); err == nil {
			schema := "http"
			if u.Scheme == "wss" {
				schema = "https"
			}
			dialOpts.HTTPHeader.Set("Origin", fmt.Sprintf("%s://%s", schema, u.Host))
		}
	}

	dialCtx, dialCancel := context.WithTimeout(ws.clientCtx, 10*time.Second)
	tc, _, err := websocket.Dial(dialCtx, targetUri, dialOpts)
	dialCancel()
	if err != nil {
		fmt.Printf("[WS ERROR] Dial remote failed: %v\n", err)
		return err
	}
	tc.SetReadLimit(8 << 20)

	newCtx, newCancel := context.WithCancel(ws.clientCtx)

	// 先替换 current 并分配新世代号，再关闭旧连接，减少重连空窗
	ws.muTarget.Lock()
	old := ws.current
	ws.connGen++
	link := &targetLink{
		gen:    ws.connGen,
		conn:   tc,
		ctx:    newCtx,
		cancel: newCancel,
	}
	ws.current = link
	ws.muTarget.Unlock()

	if old != nil {
		if old.cancel != nil {
			old.cancel()
		}
		if old.conn != nil {
			_ = old.conn.Close(websocket.StatusNormalClosure, "re-handshake")
		}
	}

	// 后台转发协程：持续把上游消息回推给客户端
	go func(l *targetLink) {
		defer l.cancel()

		for {
			tType, p, rErr := l.conn.Read(l.ctx)
			if rErr != nil {
				break
			}
			if wErr := ws.writeClient(tType, p); wErr != nil {
				break
			}
		}

		_ = l.conn.Close(websocket.StatusNormalClosure, "remote read exit")

		// 只有当前激活链路自然断开（非主动重连/客户端主动断开）时，才关闭客户端连接
		_, isCurrent := ws.clearLinkIfMatch(l.gen, l.conn)
		if isCurrent && ws.clientCtx.Err() == nil && l.ctx.Err() == nil {
			_ = ws.client.Close(websocket.StatusGoingAway, "remote disconnected")
		}
	}(link)

	return nil
}

// RelayToRemote 将客户端发来的帧转发给当前激活的上游连接；写失败则摘除并关闭失效链路。
func (ws *WsSession) RelayToRemote(msgType websocket.MessageType, payload []byte) {
	link := ws.getCurrentLink()
	if link == nil || link.conn == nil || link.ctx == nil {
		return
	}
	if link.ctx.Err() != nil {
		return
	}

	if err := ws.writeRemote(link.ctx, link.conn, msgType, payload); err != nil {
		if old, ok := ws.clearLinkIfMatch(link.gen, link.conn); ok {
			fmt.Printf("[WS ERROR] Forward to remote failed (gen=%d): %v\n", link.gen, err)
			if old.cancel != nil {
				old.cancel()
			}
			if old.conn != nil {
				_ = old.conn.Close(websocket.StatusInternalError, "relay write failed")
			}
		}
	}
}

// ============================================================================
// HTTP 代理与安全头辅助
// 排查提示：502 多为目标 URL 非法或网络不通；跨域报错看 applySecurityAndCORS
// ============================================================================

type ProxyRequest struct {
	Act     string            `json:"act"`     // 内部指令名（如 GetSystemInfo/SaveFills/SetKey）；为空则走普通 HTTP 代理
	Method  string            `json:"method"`  // 上游请求方法（GET/POST/...）
	Uri     string            `json:"uri"`     // 上游完整 URL
	Headers map[string]string `json:"headers"` // 透传请求头
	Data    interface{}       `json:"data"`    // 请求参数（GET 拼查询串，POST 支持 JSON 或表单）
	JSON    bool              `json:"json"`    // 为 true 时按 JSON 体发送
}

func applySecurityAndCORS(res *EventResponse) {
	res.Header("Content-Security-Policy", strings.Join([]string{
		"default-src 'self'",
		"connect-src 'self' ws: wss:",
		"script-src 'self' 'unsafe-inline' 'unsafe-eval'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob: http://static.anychart.com",
		"font-src 'self' data:",
		"media-src 'self' blob:",
		"object-src 'self'",
		"frame-src 'self'",
		"frame-ancestors 'self'",
		"worker-src 'self' blob:",
		"manifest-src 'self'",
		"base-uri 'self'",
		"form-action 'self'",
	}, "; "))
	res.Header("X-Content-Type-Options", "nosniff")
	res.Header("Referrer-Policy", "no-referrer")
	res.Header("Access-Control-Allow-Origin", "*")
	res.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	res.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, Accept, Origin, User-Agent")
}

func proxyHTTP(srv *EventServer, proxyReq ProxyRequest, res *EventResponse) {
	fmt.Printf("[DEBUG] Proxying POST -> Target: %s [%s]\n", proxyReq.Uri, proxyReq.Method)

	var reqBody io.Reader
	targetMethod := strings.ToUpper(proxyReq.Method)
	targetUri := proxyReq.Uri

	if proxyReq.Headers == nil {
		proxyReq.Headers = make(map[string]string)
	}

	if targetMethod == "GET" && proxyReq.Data != nil {
		if u, err := url.Parse(targetUri); err == nil {
			query := u.Query()
			if dataMap, ok := proxyReq.Data.(map[string]interface{}); ok {
				for k, v := range dataMap {
					query.Set(k, fmt.Sprintf("%v", v))
				}
			}
			u.RawQuery = query.Encode()
			targetUri = u.String()
		}
	} else if proxyReq.JSON {
		proxyReq.Headers["Content-Type"] = "application/json"
		jb, _ := json.Marshal(proxyReq.Data)
		reqBody = strings.NewReader(string(jb))
	} else if proxyReq.Data != nil {
		if dataMap, ok := proxyReq.Data.(map[string]interface{}); ok {
			values := url.Values{}
			for k, v := range dataMap {
				values.Set(k, fmt.Sprintf("%v", v))
			}
			reqBody = strings.NewReader(values.Encode())
			if _, ok := proxyReq.Headers["Content-Type"]; !ok {
				proxyReq.Headers["Content-Type"] = "application/x-www-form-urlencoded"
			}
		}
	}

	tReq, err := http.NewRequest(targetMethod, targetUri, reqBody)
	if err != nil {
		fmt.Printf("[DEBUG] Proxy http.NewRequest Failed: %v\n", err)
		res.Status(502)
		res.End(err.Error())
		return
	}
	for k, v := range proxyReq.Headers {
		tReq.Header.Set(k, v)
	}

	resp, err := srv.httpCli.Do(tReq)
	if err != nil {
		fmt.Printf("[DEBUG] Proxy httpClient.Do Failed: %v\n", err)
		res.Status(502)
		res.End(err.Error())
		return
	}
	defer resp.Body.Close()

	// 复制上游响应头，但剔除逐跳头与上游 CORS 头（由代理统一控制）
	for k, v := range resp.Header {
		s := strings.ToLower(k)
		switch s {
		case "connection", "keep-alive", "transfer-encoding", "content-length":
			continue
		}
		if strings.HasPrefix(s, "access-control-") {
			continue
		}
		res.Raw.Header()[k] = v
	}
	res.Status(resp.StatusCode)
	res.writeStatusOnce()
	if _, err := io.Copy(res.Raw, resp.Body); err != nil {
		fmt.Printf("[DEBUG] Proxy io.Copy failed (%s): %v\n", targetUri, err)
	}
}

// init 在 main() 之前自动执行，先设置 Windows 控制台窗口标题。
func init() {
	NewWinBridge().SetConsoleTitle("Z-Trader Proxy")
}

// ============================================================================
// 主入口：注册事件并启动
// ============================================================================

func main() {
	win := NewWinBridge()
	memStore := NewMemoryKV()
	fillStore := NewFillStore()

	server := NewEventServer(ListenAddr)

	server.OnStart(func(srv *EventServer) {
		fmt.Println("===================================================")
		fmt.Println("         Z-Trader Proxy (Go Windows版)         ")
		fmt.Println("===================================================")
		fmt.Printf("\n[运行中] 监听地址: http://%s\n", srv.addr)
		fmt.Println("\n>>> 正在进行底层兼容性连接测试...")
		fmt.Println("\n[注意] 本窗口为后台服务程序，请勿关闭！")
		fmt.Println("===================================================")
	})

	server.OnOpen(func(srv *EventServer, req *EventRequest, res *EventResponse) (*websocket.Conn, error) {
		// 本地代理场景跳过 Origin 校验，方便任意本地调试页接入
		return websocket.Accept(res.Raw, req.Raw, &websocket.AcceptOptions{
			InsecureSkipVerify: true,
		})
	})

	server.OnMessage(func(srv *EventServer, frame *EventFrame) {
		sess, ok := srv.getSession(frame.Fd)
		if !ok {
			return
		}

		// 控制协议 proto=1001：触发拨号/重连上游 WS，不向远端透传该控制帧本身
		var ctrl struct {
			Proto int `json:"proto"`
			C2S   struct {
				URI     string                 `json:"uri"`
				Headers map[string]interface{} `json:"headers"`
			} `json:"c2s"`
		}
		if frame.Opcode == websocket.MessageText && json.Unmarshal(frame.Data, &ctrl) == nil && ctrl.Proto == 1001 {
			targetUri := strings.TrimSpace(ctrl.C2S.URI)
			if targetUri == "" {
				return
			}
			_ = sess.DialAndRelay(targetUri, ctrl.C2S.Headers)
			return
		}

		// 普通业务帧原样转发给当前上游连接
		sess.RelayToRemote(frame.Opcode, frame.Data)
	})

	server.OnRequest(func(req *EventRequest, res *EventResponse) {
		switch req.Method() {
		case http.MethodPost:
			// 先限流再读 body，防止恶意大包耗尽内存
			req.Raw.Body = http.MaxBytesReader(res.Raw, req.Raw.Body, MaxPostBodySize)
			body, err := req.RawContent()
			if err != nil {
				res.Status(http.StatusRequestEntityTooLarge)
				res.End("Request body too large")
				return
			}

			var proxyReq ProxyRequest
			dec := json.NewDecoder(bytes.NewReader(body))
			dec.UseNumber()
			if err := dec.Decode(&proxyReq); err != nil {
				fmt.Printf("[DEBUG] JSON Decode Error: %v | Body: %s\n", err, string(body))
				res.Status(400)
				res.End("Invalid JSON string")
				return
			}

			// 内部管理/采集动作路由；未命中则退化为通用 HTTP 代理
			switch proxyReq.Act {
			case "GetSystemInfo":
				mac, info := win.GetSystemInfo()
				res.JSON(map[string]string{
					"client_mac_address": mac,
					"client_system_info": info,
				})
				return
			case "SaveFills":
				res.JSON(map[string]interface{}{"fills": fillStore.SaveFills(proxyReq.Data)})
				return
			case "GetFills":
				res.JSON(map[string]interface{}{"fills": fillStore.GetFills(proxyReq.Data)})
				return
			case "SetKey":
				params, ok := proxyReq.Data.(map[string]interface{})
				if !ok || params == nil {
					res.JSON(map[string]interface{}{"ok": false})
					return
				}
				key := trim(params["key"])
				if key == "" {
					res.JSON(map[string]interface{}{"ok": false})
					return
				}
				ttl := time.Duration(intval(params["expire"])) * time.Second
				memStore.Set(key, trim(params["value"]), ttl)
				res.JSON(map[string]interface{}{"ok": true, "key": key})
				return
			case "GetKey":
				params, ok := proxyReq.Data.(map[string]interface{})
				if !ok || params == nil {
					res.JSON(map[string]interface{}{"ok": false})
					return
				}
				key := trim(params["key"])
				if key == "" {
					res.JSON(map[string]interface{}{"ok": false})
					return
				}
				val, found := memStore.Get(key)
				res.JSON(map[string]interface{}{"ok": found, "key": key, "value": val})
				return
			}

			proxyHTTP(server, proxyReq, res)

		case http.MethodGet:
			// 过滤 Chrome DevTools 自动探测请求，减少噪音日志
			if strings.Contains(req.Path(), "com.chrome.devtools.json") {
				res.Status(http.StatusNotFound)
				res.End("404 page not found")
				return
			}
			res.SendFile(req, server.fileServ)
		}
	})

	if err := server.Start(); err != nil {
		fmt.Printf("\n[错误] 端口被占用或启动失败: %v\n", err)
		fmt.Println("按回车键退出程序...")
		_, _ = fmt.Scanln()
	}
}
