/*!
 * [Z交易系统] 
 * Z Trader System
 * 
 * @description 基于 AnyStock 的自动化/半自动化辅助交易工具
 * @copyright   Copyright (c) 2026 [hkargc at gmail dot com]
 * @license     PolyForm Noncommercial License 1.0.0 (仅限非商业用途)
 * @see         {@link https://github.com/hkargc/z-trader} 项目仓库
 * @see         {@link https://polyformproject.org} 协议详情
 * 
 * --------------------------------------------------------------------------
 * 第三方库声明 (Third-party Libraries):
 * --------------------------------------------------------------------------
 * 1. AnyStock (AnyChart)
 *    - 版权归 AnyChart 所有。
 *    - 其使用受 AnyChart 许可条款约束，商业用途需自行购买授权。
 *    - 详情访问: https://www.anychart.com
 * --------------------------------------------------------------------------
 */
"use strict";
const _this = self;
_this.importScripts("./dexie.min.js");
_this.importScripts("./jose.umd.min.js");
_this.importScripts("./papaparse.min.js");
_this.importScripts("./locutus.min.js");
_this.importScripts("./config.js?_=" + Math.random());
_this.importScripts("./common.js?_=" + Math.random());
_this.Q = {
	mdurl: '', //行情服务器
	tdurl: '', //交易服务器
	access_token: null,
	grants: {}, //从access_token解析出来的授权等信息
	client_mac_address: '',
	client_system_info: '',
	ready: false, //数据是否准备妥当
	auth: boolval(config.quote[11]["shinnytech_auth"]) //是否登录天勤系统
};
_this.uid = 1;
_this.kvs = {}; //key-value-storage
_this.db = null; //Dexie存储器
_this.up = performance.now(); //最后一次收包时间[毫秒]
_this.wss = {};
_this.NEW = {}; //服务端返回的最新数据合并而成的截面
_this.task = new Array();
_this.ISSYSTEM = false; //该连接是否包含资讯推送
_this.keepAliveInterval = 10; //心跳包间隔秒数
/**
 * 验证
 * @returns 
 */
function get_headers() {
	return {
		"Authorization": "Bearer " + Q.access_token,
		"Accept": "application/json",
		"User-Agent": "tqsdk-python 3.10.6"
	};
}
/**
 * 第一步: 登录快期系统获得access_token.先从GO缓存中取,没取到则远程获取并写入缓存
 * @returns
 */
function get_auth_token() {
	if (empty(Q.auth)) {
		Q.access_token = 'MDSESSION';
	}
	if (Q.access_token) {
		return get_md_url();
	}
	let key = md5(config.quote[11]["shinnytech_username"] + config.quote[11]["shinnytech_password"]);

	return _this.fetch(config.proxy, {
		method: "POST",
		headers: {
			"Accept": "application/json",
			"Content-Type": "application/json"
		},
		body: json_encode({
			act: "GetKey",
			data: {
				key: key
			}
		})
	}).then(function(response) {
		if (response.ok) {
			return response.json();
		}
	}).then(function(m) {
		if (m && m.ok && m.value) {
			return Q.access_token = m.value;
		}
		return _this.fetch(config.proxy, {
			method: "POST",
			headers: {
				"Accept": "application/json",
				"Content-Type": "application/json"
			},
			body: json_encode({
				method: "POST",
				json: false,
				uri: "https://auth.shinnytech.com/auth/realms/shinnytech/protocol/openid-connect/token",
				headers: get_headers(),
				data: {
					username: config.quote[11]["shinnytech_username"],
					password: config.quote[11]["shinnytech_password"],
					grant_type: "password",
					client_id: "shinny_tq",
					client_secret: "be30b9f4-6862-488a-99ad-21bde0400081"
				}
			})
		}).then(function(response) {
			if (response.ok) {
				return response.json();
			}
		}).then(function(m) {
			if (m && m.access_token) {
				Q.access_token = m.access_token;
				return _this.fetch(config.proxy, {
					method: "POST",
					headers: {
						"Accept": "application/json",
						"Content-Type": "application/json"
					},
					body: json_encode({
						act: "SetKey",
						data: {
							key: key,
							value: m.access_token,
							expire: m.expires_in
						}
					})
				}).then(function(response) {
					if (response.ok) {
						return response.json();
					}
				}).then(function(m) {
					//console.log(m);
				}).catch(function(e) {
					console.log(e);
				});
			}
		});
	}).catch(function(e) {
		console.log(e);
	}).then(function() {
		return get_md_url();
	});
}
/**
 * 授权信息[得到VIP账户的过期时间,没什么用,跳过]
 * @returns
 */
function get_auth_grant() {
	return _this.fetch(config.proxy, {
		method: "POST",
		headers: {
			'Accept': 'application/json'
		},
		body: json_encode({
			"method": "GET",
			"uri": "https://auth.shinnytech.com/auth/realms/shinnytech/rest/get-grant/tq",
			"headers": get_headers(),
			"data": {}
		})
	}).then(function(response) {
		if (response.status == 200) {
			return response.json();
		}
	}).then(function(m) {
		//console.log(m);
	}).catch(function(e) {
		//console.log(e);
	}).finally(function() {});
}
/**
 * 行情第二步: 获取行情服务器地址
 * @returns 
 */
function get_md_url() {
	if (empty(Q.auth)) {
		Q.mdurl = "wss://free-api.shinnytech.com/t/nfmd/front/mobile";
		return _this._open();
	}
	let stock = 'true'; //注意这里必须是小写字符串
	let backtest = 'false'; //是否复盘服务器
	let key = implode('-', ['mdurl', stock, backtest]); //两个参数唯一确定一条地址
	if (_this.kvs[key]) {
		Q.mdurl = _this.kvs[key];
		return _this._open();
	}
	return _this.fetch(config.proxy, {
		method: "POST",
		headers: {
			'Accept': 'application/json'
		},
		body: json_encode({
			"method": "GET",
			"uri": "https://api.shinnytech.com/ns",
			"headers": get_headers(),
			"data": {
				"stock": stock,
				"backtest": backtest
			}
		})
	}).then(function(response) {
		if (response.status == 200) {
			return response.json();
		}
	}).then(function(m) {
		if (m && m.mdurl) {
			Q.mdurl = m.mdurl;
			_this.db.table("z-kvs").put({
				type: 11,
				key: key,
				value: m.mdurl,
				expire: time() + 8 * 60 * 60
			});
		}
	}).catch(function(e) {
		//console.log(e);
	}).finally(function() {
		_this._open();
	});
}
/**
 * 获取结算价 get_settlement_data(["DCE.v2605", "SHFE.rb2605"], 10, strtotime("20260301"))
 * @param {type} symbols  一个数组
 * @param {type} days 取多少天
 * @param {type} start_date 起始时间戳 
 * @returns {undefined}
 */
function get_settlement_data(symbols, days, start_date) {
	return _this.fetch(config.proxy, {
		method: "POST",
		headers: {
			'Accept': 'application/json'
		},
		body: json_encode({
			"method": "GET",
			"uri": "https://md-settlement-system-fc-api.shinnytech.com/mss",
			"headers": get_headers(),
			"data": {
				"symbols": implode(",", symbols),
				"days": days,
				"start_date": date("Ymd", start_date)
			}
		})
	}).then(function(response) {
		if (response.status == 200) {
			return response.json();
		}
	}).then(function(m) {
		console.log(m);
	}).catch(function(e) {
		//console.log(e);
	}).finally(function() {});
}
_this._send = function(pack) {
	if (_this.wss.readyState == WebSocket.OPEN) {
		_this.wss.send(json_encode(pack));
	}
};
_this._open = function() {
	if (empty(Q.mdurl)) {
		return _this.post({
			proto: 1001,
			serialNo: 0
		}, {
			'retType': -1,
			'retMsg': '无行情地址!'
		});
	}
	if (empty(Q.access_token)) {
		return _this.post({
			proto: 1001,
			serialNo: 0
		}, {
			'retType': -1,
			'retMsg': '请检查账密!'
		});
	}
	if (Q.access_token.indexOf('.') !== -1) { //jwt
		let claims = jose.decodeJwt(Q.access_token);
		Q.grants = array_merge({}, claims["grants"]);
	}
	_this.wss = new WebSocket(Q.auth ? config.proxy : Q.mdurl);
	_this.wss.addEventListener('open', function(e) {
		Q.auth && _this._send({
			proto: 1001,
			c2s: {
				"uri": _this.Q.mdurl,
				"headers": get_headers()
			}
		});
	});
	_this.wss.addEventListener('message', function(e) {
		_this.up = performance.now();
		_this._send({ //这个机制起到流量控制的作用:服务端收到它后即刻推送累积更新,如果客户端处理不过来,可以延迟发这个指令
			"aid": "peek_message"
		});
		let diff = {}; //此次合计更新了哪些片段
		let m = json_decode(e.data);
		if (m.aid == 'rsp_login') { //登录成功响应[aid 字段不是 rtn_data 或 peek_message 则表示该包为一个指令包]
			delete m.aid;
			diff = array_replace_recursive(diff, m);
		}
		if (m.aid == 'rtn_data') { //[aid 字段为 rtn_data 表示该包的类型为业务信息截面更新包]
			for (let i in m.data) { //实现了再说,不考虑性能
				if (empty(m.data[i])) {
					continue;
				}
				m.data[i] = array_diff_assoc_recursive(m.data[i], NEW); //提取出仅改变的字段
				if (empty(m.data[i])) {
					continue;
				}
				diff = array_replace_recursive(diff, m.data[i]);
			}
		}
		if (empty(diff)) { //什么都没改
			return true;
		}
		_this.NEW = array_replace_recursive(_this.NEW, diff); //合并到主干
		if (diff["insserve_ready"]) { //行情连接OK
			_this.post({
				proto: 1001,
				serialNo: 0
			}, {
				s2c: {
					connID: 1,
					loginUserID: _this.uid,
					access_token: Q.access_token,
					keepAliveInterval: _this.keepAliveInterval
				}
			});
		}
		if (diff["notify"]) {
			let e = {

			};
			for (let k in _this.NEW["notify"]) {
				let a = _this.NEW["notify"][k];
				delete _this.NEW["notify"][k];

				let ISSYSTEM = in_array(a.level, ['SYSTEM']) ? true : false; //是否资讯推送
				ISSYSTEM && (_this.ISSYSTEM = ISSYSTEM);

				let exists = empty(e[a["code"]]) || strncasecmp(e[a["code"]], a['content'], strlen(e[a["code"]])) ? _this.ISSYSTEM : true;
				exists || console.log(print_r(Object.assign({
					"exists": exists
				}, a), true));

				_this.post({ //模拟后端推送消息
					proto: 1003,
					serialNo: 0
				}, {
					s2c: {
						type: ISSYSTEM ? -1 : -2,
						event: {
							eventType: ISSYSTEM ? -1 : -2,
							desc: ISSYSTEM ? a['content'] : json_encode({
								"desc": a['content'],
								"news": [],
								"gaps": [],
								"events": []
							})
						}
					}
				});
			}
		}
		if (diff["ticks"]) { //逐笔推送
			let ready = true;
			for (let chart_id in NEW.charts) { //确保所有订阅全部完成
				if (empty(NEW.charts[chart_id]["ready"])) {
					ready = false;
				}
			}
			if (ready) {
				for (let symbol in NEW.ticks) {
					let tickerList = [];
					let last_id = NEW.ticks[symbol]["last_id"];
					for (let j = 0;; last_id--, j++) {
						if (empty(NEW.ticks[symbol]["data"])) {
							break;
						}
						let a = NEW.ticks[symbol]["data"][last_id - 0]; //最新一条
						let b = NEW.ticks[symbol]["data"][last_id - 1]; //前一条
						if (j >= 1) { //只需保留最后一根用于下一次计算
							delete NEW.ticks[symbol]["data"][last_id];
						}
						if (empty(b) || empty(a)) {
							break;
						}
						let dir = 3; //以买一价与卖一价之间的价格撮合成交
						if (a["last_price"] <= a["bid_price1"]) { //以买一价或更低的价格成交
							dir = 2;
						}
						if (a["last_price"] >= a["ask_price1"]) { //以卖一价或更高的价格成交
							dir = 1;
						}
						let tick = {
							sequence: last_id,
							dir: dir,
							price: floatval(a["last_price"]),
							volume: intval(a["volume"] - b["volume"]),
							turnover: floatval(a["amount"] - b["amount"]),
							type: 1,
							timestamp: intval(a["datetime"] / 1000 / 1000 / 1000)
						};
						if (tick.volume && tick.price) { //这两个字段必须
							array_unshift(tickerList, tick);
						}
					}
					empty(tickerList) || _this.post({
						'proto': 3011
					}, {
						's2c': {
							security: {
								code: symbol
							},
							tickerList: tickerList
						}
					});
				}
			}
		}
		if (diff["klines"]) { //K线推送
			let ready = true;
			for (let chart_id in NEW.charts) { //确保所有订阅全部完成
				if (empty(NEW.charts[chart_id]["ready"])) {
					ready = false;
				}
			}
			if (ready) {
				for (let symbol in NEW.klines) {
					for (let duration in NEW.klines[symbol]) {
						let klList = [];
						let klines = NEW.klines[symbol][duration]["data"];
						for (let i in klines) {
							let a = klines[i];
							klList.push({
								timestamp: a['datetime'] / 1000000000,
								openPrice: round(a['open'], 1),
								highPrice: round(a['high'], 1),
								lowPrice: round(a['low'], 1),
								closePrice: round(a['close'], 1),
								volume: a['volume'],
								turnover: a['volume'] * a['close'],
								turnoverRate: 0
							});
						}
						delete NEW.klines[symbol][duration]["data"]; //这个数组太大
						if (Q.ready) { //K线更新
							_this.post({
								'proto': 3007
							}, {
								's2c': {
									security: {
										code: symbol
									},
									klList: klList
								}
							});
						} else { //K线初始化
							_this.post({
								'proto': 3103
							}, {
								's2c': {
									security: {
										code: symbol
									},
									klList: klList
								}
							});
							_this.post({ //模拟后端推送消息
								proto: 1003,
								serialNo: 0
							}, {
								s2c: {
									type: -1,
									event: {
										eventType: -1,
										desc: json_encode({
											"desc": "",
											"news": [],
											"gaps": [],
											"events": []
										})
									}
								}
							});
						}
					}
				}
				Q.ready = true; //标志初始化完毕
			}
		}
		if (diff["quotes"]) { //实时行情和合约信息
			for (let symbol in NEW.quotes) {
				let a = NEW.quotes[symbol];
				if (empty(a)) {
					continue;
				}
				let t = strtotime(a["datetime"]); //从交易所收到数据的时间
				let s2c = {
					security: {
						code: symbol
					},
					svrRecvTimeBidTimestamp: t,
					svrRecvTimeAskTimestamp: t,
					orderBookBidList: {},
					orderBookAskList: {}
				};
				for (let i = 1; i <= 10; i++) {
					if (empty(a['bid_price' + i]) || empty(a['ask_price' + i])) { //说明没有这些档位
						continue;
					}
					s2c['orderBookBidList'][i - 1] = {
						'price': floatval(a['bid_price' + i]),
						'volume': intval(a['bid_volume' + i])
					};
					s2c['orderBookAskList'][i - 1] = {
						'price': floatval(a['ask_price' + i]),
						'volume': intval(a['ask_volume' + i])
					};
				}
				_this.post({
					'proto': 3013
				}, { //相当于富途的摆盘推送
					's2c': s2c
				});
				_this.post({
					'proto': 3005
				}, { //相当于富途的实时报价推送[新增涨跌停价字段]
					's2c': {
						basicQotList: [{
							security: {
								code: symbol
							},
							updateTimestamp: t,
							volume: intval(a["volume"]),
							turnover: floatval(a["amount"]),
							curPrice: floatval(a["last_price"]),
							openPrice: floatval(a["open"]),
							lowPrice: floatval(a["lowest"]),
							highPrice: floatval(a["highest"]), //最高价
							lastClosePrice: floatval(a["pre_close"]),
							upper_limit: floatval(a["upper_limit"]), //涨跌停价不兼容富途
							lower_limit: floatval(a["lower_limit"])
						}]
					}
				});
			}
		}
		if (diff["symbols"] && NEW.symbols) { //GraphQL查询结果
			for (let query_id in NEW.symbols) {
				let a = NEW.symbols[query_id];
				delete NEW.symbols[query_id];
				if (empty(a) || empty(a["result"]) || empty(a["result"]["multi_symbol_info"])) {
					for (let i in a["errors"]) {
						a["errors"][i] && a["errors"][i]["message"] && _this.post({ //错误消息
							proto: 1003,
							serialNo: 0
						}, {
							s2c: {
								type: -2,
								event: {
									eventType: -2,
									desc: json_encode({
										"desc": a["errors"][i]["message"],
										"news": [],
										"gaps": [],
										"events": []
									})
								}
							}
						});
					}
					continue;
				}
				let [prefix, proto, hash] = explode('_', query_id); //提取...
				proto = intval(proto);

				let symbols = [];
				let futureInfoList = [];
				let expire = mktime(24, 0, 0) + 21 * 60 * 60; //明天晚上9点过期:天勤主力的选定标准为该合约持仓量和成交量均为最大后,在下一个交易日开盘后进行切换
				for (let i in a["result"]["multi_symbol_info"]) {
					let b = a["result"]["multi_symbol_info"][i];
					let c = b['underlying'] && b['underlying']['edges'] && b['underlying']['edges'][0] && b['underlying']['edges'][0]['node'] ? b['underlying']['edges'][0]['node'] : {};
					let futureInfo = {
						name: b["instrument_name"],
						minVar: c["price_tick"] || b["price_tick"], //最小变动单位,JS的||与PHP的不一样
						contractSize: c["volume_multiple"] || b["volume_multiple"], //合约规模[合约乘数]
						lower_limit: c["lower_limit"] || b["lower_limit"], //跌停板
						upper_limit: c["upper_limit"] || b["upper_limit"], //涨停板
						security: { //原始查询
							code: b["instrument_id"]
						},
						origin: { //origin_code 实际合约代码 用于下单
							code: c["instrument_id"] || b["instrument_id"]
						}
					};
					if (in_array(b["exchange_id"], ['KQ', 'KQD'])) { //主连
						futureInfo["owner"] = {
							code: b["instrument_id"]
						};
						if (empty(c)) { //是主连但没有实际合约[比如海外期货]
							delete futureInfo["origin"];
						}
					}
					futureInfoList.push(futureInfo);

					b["node"] = c;
					b["expire"] = expire;
					delete b['underlying'];
					symbols.push(b);

				}
				if (in_array(proto, [1004], true) && count(symbols)) {
					_this.post({
						proto: proto
					}, {
						s2c: {
							'time': time()
						}
					});
				}
				if (in_array(proto, [3202], true) && count(symbols)) {
					_this.db.table("z-symbols").bulkPut(symbols);

					_this.post({
						proto: proto
					}, {
						s2c: {
							symbols: symbols
						}
					});
				}
				if (in_array(proto, [3218], true) && count(futureInfoList)) {
					_this.post({
						proto: proto
					}, {
						's2c': {
							'futureInfoList': futureInfoList
						}
					});
				}
			}
		}
		if (diff["mdhis_more_data"] && empty(NEW.mdhis_more_data)) { //md行情,td交易,改成 md has_more_data 比较好理解:是否还有更多行情数据,比如取10000根K线,会分几次发送,第一次发送的包会把这个值设为true,最后一次设为false
			//所需数据已经完整发完,本项目采用charts里面的ready字段
			//console.log(NEW.mdhis_more_data)
		}
		//console.log(NEW)
	});
	_this.wss.addEventListener('error', function(e) {
		console.log(e);
		_this.post({ //(proto <= 0) && (retType == -1) 触发页面强制刷新
			proto: 0,
			serialNo: 0
		}, {
			'retType': -1,
			'retMsg': '行情连接异常!'
		});
	});
	_this.wss.addEventListener('close', function(e) {
		console.log(e);
		_this.post({ //(proto <= 0) && (retType == -1) 触发页面强制刷新
			proto: 0,
			serialNo: 0
		}, {
			'retType': -1,
			'retMsg': '行情网络故障!'
		});
	});
};
/**
 * 初始化连接
 * @param {type} m
 * @returns {undefined}
 */
_this.task[-1001] = function(m) {
	if (empty(m.c2s)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '错误的包体!'
		});
	}
	if (_this.db instanceof Dexie) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '初始化重复!'
		});
	}
	_this.db = initdb(); //
	_this.db.open().then(function() {
		return _this.db.table("z-kvs").where("expire").between(1, time()).delete().then(function(n) {
			return _this.db.table("z-kvs").each(function(a) {
				if (a.type == 11) {
					_this.kvs[a.key] = a.value;
				}
			});
		}).then(function() {
			return get_auth_token();
		});
	}).catch(function(e) {
		console.log(e.stack || e);
	});
};
/**
 * 保活心跳
 * @param {type} m
 * @returns {undefined}
 */
_this.task[1004] = function(m) {
	if (empty(m.c2s)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '错误的包体!'
		});
	}
	if ((performance.now() - _this.up + 1000) >= (_this.keepAliveInterval * 1000)) { //假定来回一次耗时1秒
		ins_query(m.proto, { //每空闲一段时间发一个指令
			instrument_id: ['KQ.m@CFFEX.IF']
		});
	}
	_this.ISSYSTEM || _this.post({ //模拟后端推送消息
		proto: 1003,
		serialNo: 0
	}, {
		s2c: {
			type: -1,
			event: {
				eventType: -1,
				desc: json_encode({
					"desc": "",
					"news": [],
					"gaps": [],
					"events": []
				})
			}
		}
	});
	return _this.post(m, {
		's2c': {
			'time': time()
		}
	});
};
/**
 * 获取静态数据
 * @param {type} m
 * @returns {undefined}
 */
_this.task[3202] = function(m) {
	if (empty(m.c2s)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '错误的包体!'
		});
	}
	if (m.c2s.secType == 10) { //获取所有期货
		let now = time();
		let exist = true;
		let symbols = [];
		return _this.db.table("z-symbols").each(function(a) {
			if (a.expire <= now) { //只要有一个过期就停止
				symbols = [];
				exist = false;
				return false;
			}
			symbols.push(a);
		}).then(function() {
			count(symbols) && _this.post(m, {
				s2c: {
					symbols: symbols
				}
			});
			count(symbols) || _this.db.table("z-symbols").clear().then(function() {
				ins_query(m.proto, { //这里发出一个GraphQL查询包,在message里面响应
					"class": ["FUTURE", "CONT"],
					"exchange_id": ["CFFEX", "SHFE", "DCE", "CZCE", "INE", "GFEX", "KQ", "KQD"],
					"expired": false
				});
			});
		}).catch(function(e) {

		});
	}
	if (empty(m.c2s.securityList)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '缺少标的物!'
		});
	}
	let staticInfoList = {};
	for (let i in m.c2s.securityList) {
		let security = m.c2s.securityList[i];
		staticInfoList[i] = {
			basic: {
				security: security,
				lotSize: 1,
				secType: 10, //当前只支持大陆期货
				name: security['code'],
				delisting: 0, //是否退市状态,必须为0
				exchType: 101 //交易所,不会入库,大于0的值就行 101天勤
			}
		};
	}
	return _this.post(m, {
		s2c: {
			staticInfoList: staticInfoList
		}
	});
};
/**
 * 获取期货合约资料
 * @param {type} m
 * @returns {undefined}
 */
_this.task[3218] = function(m) {
	if (empty(m.c2s)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '错误的包体!'
		});
	}
	if (empty(m.c2s.securityList)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '缺少标的物!'
		});
	}
	let instrument_id = [];
	for (let i in m.c2s.securityList) {
		let security = m.c2s.securityList[i];
		instrument_id.push(security['code']);
	}
	ins_query(m.proto, { //这里发出一个GraphQL查询包,在message里面响应
		instrument_id: instrument_id
	});
};
/**
 * 查询交易日期
 * @param {type} m
 * @returns {undefined}
 */
_this.task[3219] = function(m) {
	if (empty(m.c2s)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '错误的包体!'
		});
	}
	if (empty(m.c2s.beginTime)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '无起始时间!'
		});
	}
	if (empty(m.c2s.endTime)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '无结束时间!'
		});
	}

	let key = implode('-', ['HOLIDAYS', md5('shinny_chinese_holiday')]);
	let HOLIDAYS = _this.kvs[key] ?? []; //非周六周日的假期

	let cb = function() {
		let beginTime = strtotime(m.c2s.beginTime) * 1;
		let endTime = strtotime(m.c2s.endTime) * 1;
		let zero = min(beginTime, endTime);
		let week = date('w', zero) * 1; //今天周几,0为周日
		let tradeDateList = [];
		for (let i = 0;; i++) {
			let w = (week + i) % 7;
			if (w == 0) {
				continue;
			}
			if (w == 6) {
				continue;
			}
			let timestamp = zero + i * 24 * 60 * 60;
			if (timestamp > endTime) {
				break;
			}
			if (in_array(timestamp, HOLIDAYS)) {
				continue;
			}
			tradeDateList.push({
				timestamp: timestamp
			});
		}
		return _this.post(m, {
			's2c': {
				tradeDateList: tradeDateList
			}
		});
	};

	empty(HOLIDAYS) || cb();
	empty(HOLIDAYS) && _this.fetch(config.proxy, {
		method: "POST",
		headers: {
			'Accept': 'application/json'
		},
		body: json_encode({
			"method": "GET",
			"uri": "https://files.shinnytech.com/shinny_chinese_holiday.json",
			"headers": get_headers(),
			"data": {

			}
		})
	}).then(function(response) {
		if (response.status == 200) {
			return response.json();
		}
	}).then(function(list) {
		let start = mktime(0, 0, 0, 1, 1, 2017);
		for (let i in list) {
			let time = strtotime(list[i]);
			if (time <= start) {
				continue;
			}
			HOLIDAYS.push(time);
		}
		_this.db.table("z-kvs").put({
			type: 11,
			key: key,
			value: HOLIDAYS,
			expire: time() + 8 * 60 * 60
		});
	}).catch(function(e) {
		//console.log(e);
	}).finally(function() {
		cb();
	});
};
/**
 * 获取历史K线.天勤支持任意周期[需要调整此处和上层逻辑].暂时兼容富途.暂时只支持一个图表只能调用一次
 * @param {type} m
 * @returns {undefined}
 */
_this.task[3103] = function(m) {
	if (empty(m.c2s)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '错误的包体!'
		});
	}
	if (empty(m.c2s.security)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '没有标的物!'
		});
	}
	let code = m.c2s.security.code;
	let klType = m.c2s.klType;
	let beginTime = strtotime(m.c2s.beginTime);
	let endTime = strtotime(m.c2s.endTime);
	let rehabType = m.c2s.rehabType;
	if (empty(KL2SUB[klType])) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '不支持的周期!'
		});
	}
	for (let chart_id in NEW.charts) { //确保只调用一次
		if (strpos(chart_id, "PYSDK_realtime_0") !== false) {
			return _this.post(m, {
				'retType': -1,
				'retMsg': '只能一个图!'
			});
		}
	}
	_this._send({ //支持多个的暂时搞一个
		"aid": "set_chart",
		'chart_id': 'PYSDK_realtime_0' + substr(md5(mt_rand()), 0, -1),
		'ins_list': implode(",", [code]), //填空表示删除该图表
		'duration': array_last(KL2SUB[klType]) * 60 * 1000 * 1000 * 1000,
		'view_width': 10000
	});
};
/**
 * 订阅实时数据
 * @param {type} m
 * @returns {undefined}
 */
_this.task[3001] = function(m) {
	if (empty(m.c2s)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '错误的包体!'
		});
	}
	if (empty(m.c2s.securityList)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '错误的包体!'
		});
	}
	let ins_list = NEW.ins_list ? explode(",", NEW.ins_list) : []; //全量订阅
	for (let i in m.c2s.securityList) {
		ins_list.push(m.c2s.securityList[i]["code"]);
	}
	ins_list = array_unique(ins_list);
	_this._send({ //订阅盘口实时数据.支持多个
		"aid": "subscribe_quote",
		"ins_list": implode(",", ins_list)
	});
	let chart_id = 'PYSDK_realtime_1' + substr(md5(mt_rand()), 0, -1);
	for (let id in NEW.charts) { //覆盖上一个chart
		if (strpos(id, "PYSDK_realtime_1") !== false) {
			chart_id = id;
		}
	}
	_this._send({ //订阅Tick.支持多个
		"aid": "set_chart",
		'chart_id': chart_id,
		'ins_list': implode(",", ins_list),
		'duration': 0, //为0是订阅Tick
		'view_width': 2
	});
	return _this.post(m, {
		's2c': {}
	});
};
/**
 * 获取快照信息[兼容]
 * @param {type} m
 * @returns {undefined}
 */
_this.task[3203] = function(m) {
	if (empty(m.c2s)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '错误的包体!'
		});
	}
	if (empty(m.c2s.securityList)) {
		return _this.post(m, {
			'retType': -1,
			'retMsg': '缺少标的物!'
		});
	}
	let snapshotList = {};
	for (let i in m.c2s.securityList) {
		let security = m.c2s.securityList[i];
		snapshotList[i] = {
			basic: {
				security: security
			}
		};
	}
	return _this.post(m, {
		's2c': {
			snapshotList: snapshotList
		}
	});
};
/**
 * 获取牛熊证[兼容]
 * @param {type} m
 * @returns {undefined}
 */
_this.task[3210] = function(m) {
	return _this.post(m, {
		's2c': {
			warrantDataList: [],
			lastPage: true,
			allCount: 0
		}
	});
};
/**
 * 返回数据至上一级
 * @param {type} m
 * @param {type} s2c
 * @returns {undefined}
 */
_this.post = function(m, s2c) {
	_this.postMessage([array_replace_recursive({
		name: _this.name,
		proto: intval(m.proto),
		serialNo: intval(m.serialNo),
		s2c: {
			wk: 0
		},
		retMsg: '',
		retType: 0,
		errCode: 0
	}, s2c), _this.name]);
};
/**
 * 接收上一级数据
 */
_this.addEventListener('message', function(e) {
	let m = e.data;
	_this.task[m['proto']](m);
}, false);
/**
 * 执行一个GraphQL查询.此接口发出查询,由message事件接收结果
 * 改编自TQSDK,字段定义在 ins_schema.py 里面,可查字段由rootQuery定义
 * @returns {undefined}
 */
function ins_query(proto, params) {
	let query_id = `PYSDK_${proto}_${md5(mt_rand())}`; //不清楚服务端会不会对这个值进行分析进而触发流控
	let variables = array_merge({
		"class": [], //数组 'BOND':债券 'COMBINE':组合 'CONT':主连 'FUND':基金 'FUTURE':期货 'INDEX':指数 'OPTION':期权 'SPOT':现货 'STOCK':股票
		"exchange_id": [], //交易所代码 KQ:快期[所有主连都属于KQ] KQD:外盘主连[延时15分钟,class为FUTURE] CFFEX:中金所 SHFE:上期所 DCE:大商所 CZCE:郑商所 INE:能源交易所 SSE:上交所 SZSE:深交所 GFEX:广期所
		"instrument_id": [], //合约代码
		"product_id": [], //指定品种 如螺纹、铁矿石
		"categories": [], //所属板块 'AGRICULTURAL', 'CHEMICAL', 'COAL', 'EQUITY_INDEX', 'FERROUS', 'GRAIN', 'GREASE', 'LIGHT_INDUSTRY', 'NONFERROUS_METALS', 'OIL', 'PRECIOUS_METALS', 'SOFT_COMMODITY', 'TREASURY_BOND'
		"expired": false, //是否已到期
		"has_night": null, //是否有夜盘
		"has_derivatives": null, //是否有衍生品
		"timestamp": 0 //回测时间点
	}, params);
	/**
	let params = { //这份配置是获取大陆期货主连及对应标的资料
		"class": ["CONT"],
		"exchange_id": ['KQ'],
		"expired": false
	};
	
	let params = { //这份配置是获取海外期货主连代码[没有提供对应标的资料]
		"class": ["FUTURE"],
		"exchange_id": ['KQD'],
		"expired": false
	};
	
	let params = { //这份配置是获取所有线上可交易期货
		"class": ["FUTURE"],
		"exchange_id": ["CFFEX", "SHFE", "DCE", "CZCE", "INE", "GFEX"],
		"expired": false
	};
	**/
	let headArray = [];
	let bodyArray = [];
	for (let key in variables) { //按需填单,否则排错比较棘手[相当于防SQL注入] 不厌其烦!!!
		if (in_array(key, ["instrument_id", "exchange_id", "product_id", "class", "categories"]) && is_array(variables[key]) && count(variables[key])) { //数组+非空
			for (let k in variables[key]) {
				variables[key][k] = trim(variables[key][k]);
				if (empty(variables[key][k])) { //字符串+非空
					delete variables[key][k];
				}
			}
			variables[key] = array_values(variables[key] ?? []); //重组
			if (empty(variables[key])) { //为空的要删除
				delete variables[key];
			} else {
				let type = "String";
				if (in_array(key, ["class"])) {
					type = "Class";
				}
				if (in_array(key, ["categories"])) {
					type = "Category";
				}
				headArray.push(`$${key}:[${type}]`);
				bodyArray.push(`${key}:$${key}`);
			}
		} else if (in_array(key, ["expired", "has_night", "has_derivatives"]) && is_bool(variables[key])) {
			headArray.push(`$${key}:Boolean`);
			bodyArray.push(`${key}:$${key}`);
		} else if (in_array(key, ["timestamp"]) && is_int(variables[key]) && variables[key]) {
			headArray.push(`$${key}:Int64`);
			bodyArray.push(`${key}:$${key}`);
		} else { //非查询字段范围
			delete variables[key];
		}
	}
	if (empty(headArray) || empty(bodyArray)) { //禁止全量查询
		return false;
	}
	let queryHead = "(" + implode(',', headArray) + ")";
	let queryBody = "(" + implode(',', bodyArray) + ")";
	let query = `
        query${queryHead}{
            multi_symbol_info${queryBody}{
				... on basic {
					#instrument_name_wh
					price_decs
					price_tick
					#ins_id
					instrument_id
					exchange_id
					instrument_name
					trading_time {
						day
						night
					}
					class
					#py_wh
					#english_name
					trading_day
					#derivatives{
					#	count
					#	edges {
					#		underlying_multiple
					#		node { 
					#			... on basic { 
					#				instrument_id
					#			}
					#		}
					#	}
					#}
				}
				... on tradeable {
					upper_limit
					lower_limit
					volume_multiple
					quote_multiple
					pre_close
				}
				... on future {
					categories{
						id
						name
					}
					close_max_limit_order_volume
					close_max_market_order_volume
					close_min_limit_order_volume
					close_min_market_order_volume
					commission
					delivery_month
					delivery_year
					expire_datetime
					expired
					margin
					max_limit_order_volume
					max_market_order_volume
					min_limit_order_volume
					min_market_order_volume
					mmsa
					open_max_limit_order_volume
					open_max_market_order_volume
					open_min_limit_order_volume
					open_min_market_order_volume
					position_limit
					pre_open_interest
					pre_open_interest2
					product_id
					#product_short_name
					#product_short_name_wh
					settlement_price
				}
				... on derivative {
                    underlying {
                        edges {
                            node {
                                ... on basic {
                                    #instrument_name_wh
									price_decs
									price_tick
									#ins_id
									instrument_id
									exchange_id
									instrument_name
									trading_time {
										day
										night
									}
									class
									#py_wh
									#english_name
									trading_day
									#derivatives{
									#	count
									#	edges {
									#		underlying_multiple
									#		node { 
									#			... on basic { 
									#				instrument_id
									#			}
									#		}
									#	}
									#}
                                }
								... on tradeable {
									upper_limit
									lower_limit
									volume_multiple
									quote_multiple
									pre_close
								}
                                ... on future {
									categories{
										id
										name
									}
									close_max_limit_order_volume
									close_max_market_order_volume
									close_min_limit_order_volume
									close_min_market_order_volume
									commission
									delivery_month
									delivery_year
									expire_datetime
									expired
									margin
									max_limit_order_volume
									max_market_order_volume
									min_limit_order_volume
									min_market_order_volume
									mmsa
									open_max_limit_order_volume
									open_max_market_order_volume
									open_min_limit_order_volume
									open_min_market_order_volume
									position_limit
									pre_open_interest
									pre_open_interest2
									product_id
									#product_short_name
									#product_short_name_wh
									settlement_price
                                }
                            }
                        }
                    }
                }
            }
        }
    `;
	_this._send({
		aid: "ins_query",
		query_id: query_id,
		query: query,
		variables: variables
	});
}