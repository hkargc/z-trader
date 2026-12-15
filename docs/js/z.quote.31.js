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
_this.importScripts("./locutus.min.js");
_this.importScripts("./config.js?_=" + Math.random());
_this.importScripts("./common.js?_=" + Math.random());
_this.Q = {
	mdurl: 'wss://webapi-quote.futunn.com/ws', //行情服务器
	tdurl: 'wss://webapi-trade.futunn.com/ws', //交易服务器
	access_key: implode('-', ['futu_access_token'])
};
_this.kvs = {}; //key-value-storage
_this.db = null; //Dexie存储器
_this.wss = {};
_this.task = new Array();
function get_headers() {
	return {
		"Authorization": `Bearer ${kvs[Q.access_key]}`,
		"Accept": "application/json",
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36"
	};
}
_this._send = function(pack) {
	if (_this.wss.readyState == WebSocket.OPEN) {
		_this.wss.send(json_encode(pack));
	}
};

_this._open = function() {
	if (empty(kvs[Q.access_key])) {
		return _this.post({
			proto: 1001,
			serialNo: 0
		}, {
			'retType': -10086,
			'retMsg': '登录出错了!'
		});
	}
	_this.wss = new WebSocket('http://127.0.0.1:10086/');
	_this.wss.addEventListener('open', function(e) {
		_this._send({
			proto: 1001,
			c2s: {
				"uri": 'wss://webapi-quote.futunn.com/ws'
			}
		});
		_this.setTimeout(function() {
			_this._send({
				"action": "auth",
				"data": {
					"auth_type": "oauth2",
					"authorization": `Bearer ${kvs[Q.access_key]}`
				}
			})
		}, 2000);
	});
	_this.wss.addEventListener('message', function(e) {
		let m = json_decode(e.data);
		if(m.code == 4002){
			return _this.post({
				proto: 1001,
				serialNo: 0
			}, {
				'retType': -10086,
				'retMsg': '登录出错了!'
			});
		}
		if(m.session_id){ //行情连接OK
			_this.post({
				proto: 1001,
				serialNo: 0
			}, {
				s2c: {
					connID: 1,
					loginUserID: _this.uid,
					keepAliveInterval: 10
				}
			});
		}
		
		console.log(m)
	});
	_this.wss.addEventListener('error', function(e) {
		_this.post({
			proto: 1001,
			serialNo: 0
		}, {
			'retType': -1,
			'retMsg': '连接出错了!'
		});
	});
	_this.wss.addEventListener('close', function(e) {
		_this.post({
			proto: 1001,
			serialNo: 0
		}, {
			'retType': -1,
			'retMsg': '连接已关闭!'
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
				if (a.type == 31) {
					_this.kvs[a.key] = a.value;
				}
			});
		}).then(function() {
			_this._open();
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
	let code_list = [];
	for(let i in m.c2s.securityList){
		let a = m.c2s.securityList[i];
		code_list.push(implode(".", ['HK', a['code']]));
	}
	if(empty(code_list)){
		return _this.post(m, {
			'retType': -1,
			'retMsg': '空标的列表!'
		});
	}
	_this.fetch('http://127.0.0.1:10086/', {
		method: "POST",
		headers: {
			'Accept': 'application/json'
		},
		body: json_encode({
			"method": "POST",
			"json": true,
			"uri": "https://webapi.futunn.com/api/v1.0/quote/stock-basicinfo",
			"headers": get_headers(),
			"data": {
				"code_list": code_list
			}
		})
	}).then(function(response) {
		if (response.ok) {
			return response.json();
		}
	}).then(function(m) {
		let staticInfoList = {};
		console.log(m)
		return;
		return _this.post(m, {
			s2c: {
				staticInfoList: staticInfoList
			}
		});
	}).catch(function(e) {
		console.log(e)
	}).finally(function() {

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
	console.log(m)
	_this.task[m['proto']](m);
}, false);