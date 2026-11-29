//go:build windows && amd64

//go:generate goversioninfo -manifest=main.manifest
/*
- 项目名称：Z-Trader
- 文件名称：main.go
- 代码生成：Gemini (AI 助手)
- 创建日期：2026年9月1日
 *
- 功能说明：
-   本代码文件由 Gemini 辅助生成与优化。
-   作为 Z-Trader 系统的主入口文件，负责程序的初始化与核心逻辑调度。
 *
- 版权声明：
-   Copyright (c) 2026 Z-Trader. 保留所有权利。
*/

package main

import (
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
	_ "modernc.org/sqlite"
)

// --- 全局常量配置 ---
const (
	ListenAddr = "127.0.0.1:10086" // 本地监听地址与端口
)

var (
	// 【Windows DLL 加载】
	// syscall.NewLazyDLL 延迟加载 DLL，只有在真正调用 Proc 时才尝试打开文件
	dll = syscall.NewLazyDLL(realpath("libs/WinDataCollect64.dll"))
	// 获取 DLL 内部导出的函数：CTP_GetSystemInfo
	getSysInfoFn = dll.NewProc("?CTP_GetSystemInfo@@YAHPEADAEAH@Z")
	// 初始化安全的静态文件服务器，直接锁定在 docs 目录下
	fileServer = http.FileServer(http.Dir(realpath("docs")))
	// 全局复用的 HTTP 客户端
	httpClient = &http.Client{
		Timeout: 30 * time.Second,
	}
)

func trim(v interface{}) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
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
	case int64:
		f = float64(val)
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
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return 0
		}
		return int64(val)
	case string:
		s := strings.TrimSpace(val)
		if s == "" {
			return 0
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return int64(f)
		}
		return 0
	default:
		return 0
	}
}

func realpath(path string) string {
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), path)
}

func GetSystemInfo() (string, string) {

	// 1. 获取 MAC 地址 (增加物理网卡过滤)
	macAddr := "00:00:00:00:00:00"
	interfaces, err := net.Interfaces()
	if err != nil {
		fmt.Printf("[DEBUG] Net interfaces error: %v\n", err)
	}
	sort.Slice(interfaces, func(i, j int) bool {
		return interfaces[i].Index < interfaces[j].Index
	})
	for _, inter := range interfaces {
		// 过滤：需启用、非虚拟回环、且有硬件地址
		if (inter.Flags&net.FlagUp != 0) && (inter.Flags&net.FlagLoopback == 0) && len(inter.HardwareAddr) == 6 {
			macAddr = inter.HardwareAddr.String()
			fmt.Printf("[DEBUG] Found active MAC: %s (Interface: %s)\n", macAddr, inter.Name)
			break
		}
	}

	// 2. 准备 DLL 缓冲区 (使用 512 字节具备更好的兼容性)
	buf := make([]byte, 512)
	length := int32(len(buf))

	// 获取底层数据的真实内存地址
	// 使用 &buf[0] 明确传递 C 函数需要的 char* 指针首地址
	pBuf := uintptr(unsafe.Pointer(&buf[0]))
	pLen := uintptr(unsafe.Pointer(&length))

	// 3. 执行 DLL 调用
	ret, _, _ := getSysInfoFn.Call(pBuf, pLen)

	sysInfo := ""
	if ret == 0 {
		// 检查 DLL 写回的实际长度
		if length > 0 && int(length) <= len(buf) {
			// 严格根据 DLL 返回的长度截取实际写入的字节
			rawData := buf[:length]

			// 如果末尾包含 C 风格的结束符 \x00，进行裁剪
			if len(rawData) > 0 && rawData[len(rawData)-1] == 0 {
				rawData = rawData[:len(rawData)-1]
			}

			// 进行 Base64 编码
			sysInfo = base64.StdEncoding.EncodeToString(rawData)

			// 打印部分结果用于验证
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

var (
	dbConn *sql.DB
	dbMu   sync.Mutex
)

func getDB() (*sql.DB, error) {
	if dbConn != nil {
		return dbConn, nil
	}

	dbPath := realpath("database/main.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, err
	}

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", filepath.ToSlash(dbPath))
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
		db.Close()
		fmt.Printf("[DB ERROR] CREATE TABLE failed: %v\n", err)
		return nil, err
	}

	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS trade_date_time ON fills (trade_date_time)`); err != nil {
		db.Close()
		fmt.Printf("[DB ERROR] CREATE INDEX failed: %v\n", err)
		return nil, err
	}

	dbConn = db
	return dbConn, nil
}

func SaveFills(rawData interface{}) []map[string]interface{} {
	dbMu.Lock()
	defer dbMu.Unlock()

	fills := []map[string]interface{}{}

	rows, ok := rawData.([]interface{})
	if !ok {
		return fills
	}

	db, err := getDB()
	if err != nil {
		fmt.Printf("[DB ERROR] getDB failed: %v\n", err)
		return fills
	}

	tx, err := db.Begin()
	if err != nil {
		fmt.Printf("[DB ERROR] Begin failed: %v\n", err)
		return fills
	}
	defer tx.Rollback()

	for _, item := range rows {
		row, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if row["trade_id"] == nil || trim(row["trade_id"]) == "" {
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

func GetFills(rawData interface{}) []map[string]interface{} {
	dbMu.Lock()
	defer dbMu.Unlock()

	fills := []map[string]interface{}{}

	db, err := getDB()
	if err != nil {
		fmt.Printf("[DB ERROR] getDB failed: %v\n", err)
		return fills
	}

	conds := []string{"1=1"}
	args := []interface{}{}

	if params, ok := rawData.(map[string]interface{}); ok && params != nil {
		if beginTime := intval(params["beginTime"]); beginTime > 0 {
			beginTime *= 1000000000
			conds = append(conds, "trade_date_time >= ?")
			args = append(args, beginTime)
		}
		if endTime := intval(params["endTime"]); endTime > 0 {
			endTime *= 1000000000
			conds = append(conds, "trade_date_time <= ?")
			args = append(args, endTime)
		}
	}

	query := fmt.Sprintf(`SELECT
		trade_id, order_id, exchange_trade_id, exchange_id,
		instrument_id, direction, offset, price, volume, trade_date_time,
		commission, hedge_flag, seqno, user_id
	FROM fills
	WHERE %s
	ORDER BY trade_date_time ASC`, strings.Join(conds, " AND "))

	rows, err := db.Query(query, args...)
	if err != nil {
		fmt.Printf("[DB ERROR] SELECT fills failed: %v\n", err)
		return fills
	}
	defer rows.Close()

	for rows.Next() {
		var (
			trade_id          sql.NullString
			order_id          sql.NullString
			exchange_trade_id sql.NullString
			exchange_id       sql.NullString
			instrument_id     sql.NullString
			direction         sql.NullString
			offset            sql.NullString
			price             sql.NullFloat64
			volume            sql.NullInt64
			trade_date_time   sql.NullInt64
			commission        sql.NullFloat64
			hedge_flag        sql.NullString
			seqno             sql.NullInt64
			user_id           sql.NullString
		)

		if err := rows.Scan(
			&trade_id, &order_id, &exchange_trade_id, &exchange_id,
			&instrument_id, &direction, &offset, &price, &volume, &trade_date_time,
			&commission, &hedge_flag, &seqno, &user_id,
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

// 【协议定义】
// ProxyRequest 对应 POST 提交的 JSON 结构体
type ProxyRequest struct {
	Act     string            `json:"act"`     // 指令动作，如 "GetSystemInfo"
	Method  string            `json:"method"`  // 中转目标的方法：GET 或 POST
	Uri     string            `json:"uri"`     // 中转的目标 URL 地址
	Headers map[string]string `json:"headers"` // 需要透传给目标的 HTTP Header
	Data    interface{}       `json:"data"`    // 需要发送的数据载体
	JSON    bool              `json:"json"`    // 是否以 JSON 格式发送数据
}

func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// 1. 升级连接 (Accept)
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		fmt.Printf("[WS ERROR] Accept failed: %v\n", err)
		return
	}
	defer c.Close(websocket.StatusNormalClosure, "handler exit")
	c.SetReadLimit(8 << 20)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	var (
		targetConn *websocket.Conn
		muClient   sync.Mutex
		muRemote   sync.Mutex
	)

	// 2. 消息循环 (Client -> Server)
	for {
		mType, message, err := c.Read(ctx)
		if err != nil {
			break
		}

		var msg map[string]interface{}
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}

		// 3. 识别特定握手协议 (proto 1001)
		if proto, ok := msg["proto"].(float64); ok && int(proto) == 1001 {
			if targetConn != nil {
				targetConn.Close(websocket.StatusNormalClosure, "re-handshake")
				targetConn = nil
			}

			c2s, _ := msg["c2s"].(map[string]interface{})
			targetUri, _ := c2s["uri"].(string)

			// 构造拨号参数
			dialOptions := &websocket.DialOptions{
				HTTPHeader:      make(http.Header),
				CompressionMode: websocket.CompressionContextTakeover,
			}

			// 复制原始 Headers
			if h, ok := c2s["headers"].(map[string]interface{}); ok {
				for k, v := range h {
					dialOptions.HTTPHeader.Set(k, fmt.Sprintf("%v", v))
				}
			}

			// 修正 Origin
			if dialOptions.HTTPHeader.Get("Origin") == "" {
				if u, err := url.Parse(targetUri); err == nil {
					schema := "http"
					if u.Scheme == "wss" {
						schema = "https"
					}
					dialOptions.HTTPHeader.Set("Origin", fmt.Sprintf("%s://%s", schema, u.Host))
				}
			}

			fmt.Printf("[DEBUG] Dialing Target: %s\n", targetUri)

			// 4. 拨号到目标服务器
			tc, _, err := websocket.Dial(ctx, targetUri, dialOptions)
			if err != nil {
				fmt.Printf("[WS ERROR] Dial remote failed: %v\n", err)
				continue
			}
			tc.SetReadLimit(8 << 20)
			targetConn = tc

			// 5. 启动反向转发协程 (Remote -> Client)
			go func(remote *websocket.Conn) {
				defer cancel()
				defer remote.Close(websocket.StatusNormalClosure, "remote gone")

				for {
					tType, p, err := remote.Read(ctx)
					if err != nil {
						return
					}
					muClient.Lock()
					err = c.Write(ctx, tType, p)
					muClient.Unlock()
					if err != nil {
						return
					}
				}
			}(targetConn)
			continue
		}

		// 6. 普通消息转发 (Client -> Remote)
		if targetConn != nil {
			muRemote.Lock()
			err := targetConn.Write(ctx, mType, message)
			muRemote.Unlock()
			if err != nil {
				fmt.Printf("[WS ERROR] Forward to remote failed: %v\n", err)
			}
		}
	}
}

// 【主路由处理器】
func mainHandler(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, Accept, Origin, User-Agent")

	// 0. 拦截浏览器的预检请求（OPTIONS），直接返回 200
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	// 1. 如果请求包含 Upgrade: websocket，则进入 WebSocket 代理逻辑
	if strings.ToLower(r.Header.Get("Upgrade")) == "websocket" {
		handleWebSocket(w, r)
		return
	}

	// 2. 处理 POST 请求 (代理中转与 DLL 指令)
	if r.Method == http.MethodPost {
		// 读取客户端上传的 JSON 体
		body, _ := io.ReadAll(r.Body)
		var proxyReq ProxyRequest
		if err := json.Unmarshal(body, &proxyReq); err != nil {
			fmt.Printf("[DEBUG] JSON Unmarshal Error: %v | Body: %s\n", err, string(body))
			http.Error(w, "Invalid JSON string", 400)
			return
		}

		// 【特殊分支】调用 DLL 获取系统信息
		if proxyReq.Act == "GetSystemInfo" {
			mac, info := GetSystemInfo()
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{
				"client_mac_address": mac,
				"client_system_info": info,
			})
			return
		}

		// 【特殊分支】成交入库
		if proxyReq.Act == "SaveFills" {
			fills := SaveFills(proxyReq.Data)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"fills": fills,
			})
			return
		}

		// 【特殊分支】按成交时间查询成交记录
		if proxyReq.Act == "GetFills" {
			fills := GetFills(proxyReq.Data)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"fills": fills,
			})
			return
		}

		// 【核心代理中转逻辑】
		fmt.Printf("[DEBUG] Proxying POST -> Target: %s [%s]\n", proxyReq.Uri, proxyReq.Method)
		var reqBody io.Reader
		targetMethod := strings.ToUpper(proxyReq.Method)
		targetUri := proxyReq.Uri

		if proxyReq.Headers == nil {
			proxyReq.Headers = make(map[string]string)
		}

		// 注入 gzip 压缩头
		proxyReq.Headers["Accept-Encoding"] = "gzip"

		// 【参数处理逻辑】
		if targetMethod == "GET" && proxyReq.Data != nil {
			u, err := url.Parse(targetUri)
			if err == nil {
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
			values := url.Values{}
			if dataMap, ok := proxyReq.Data.(map[string]interface{}); ok {
				for k, v := range dataMap {
					values.Set(k, fmt.Sprintf("%v", v))
				}
				reqBody = strings.NewReader(values.Encode())
				if _, ok := proxyReq.Headers["Content-Type"]; !ok {
					proxyReq.Headers["Content-Type"] = "application/x-www-form-urlencoded"
				}
			}
		}

		// 构造并执行外发请求
		tReq, _ := http.NewRequest(targetMethod, targetUri, reqBody)
		for k, v := range proxyReq.Headers {
			tReq.Header.Set(k, v)
		}

		resp, err := httpClient.Do(tReq)
		if err != nil {
			fmt.Printf("[DEBUG] Proxy Request Failed: %v\n", err)
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()

		// 复制 Header 和状态码
		for k, v := range resp.Header {
			if strings.HasPrefix(strings.ToLower(k), "access-control-") {
				continue
			}
			w.Header()[k] = v
		}
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
		return
	}

	// 3. 处理 GET 请求 (静态文件服务器)
	if r.Method == http.MethodGet {
		// Chrome DevTools 请求过滤
		if strings.Contains(r.URL.Path, "com.chrome.devtools.json") {
			http.NotFound(w, r)
			return
		}

		// 直接交给标准库处理：
		// 1. 自动防止 ../ 或 ..\ 目录穿越攻击
		// 2. 访问目录时自动查找 index.html
		// 3. 文件不存在时自动返回 404 Not Found
		fileServer.ServeHTTP(w, r)
		return
	}
}

func init() {
	syscall.MustLoadDLL("kernel32.dll").MustFindProc("SetConsoleTitleW").Call(
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Z-Trader Proxy"))),
	)
}

func main() {
	fmt.Println("===================================================")
	fmt.Println("         Z-Trader Proxy (Go Windows版)         ")
	fmt.Println("===================================================")
	fmt.Printf("\n[运行中] 监听地址: http://%s\n", ListenAddr)
	fmt.Println("\n>>> 正在进行底层兼容性连接测试...")
	fmt.Println("\n[注意] 本窗口为后台服务程序，请勿关闭！")
	fmt.Println("===================================================")

	http.HandleFunc("/", mainHandler)

	err := http.ListenAndServe(ListenAddr, nil)
	if err != nil {
		fmt.Printf("\n[错误] 端口被占用或启动失败: %v\n", err)
		fmt.Println("按回车键退出程序...")
		fmt.Scanln()
	}
}
