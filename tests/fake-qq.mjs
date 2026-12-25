// Preloaded in a child process. No credentials, sockets, or external calls.
import assert from 'node:assert/strict';
globalThis.fetch = async url => {
  const data = {
    'https://bots.qq.com/app/getAppAccessToken': {access_token: 'fixture'},
    'https://api.sgroup.qq.com/gateway/bot': {url: 'wss://example.qq.com'}
  };
  assert.ok(Object.hasOwn(data,url));
  return {ok:true,json:async()=>data[url]};
};
let code;
console.error = message => { code = message.match(/配对 ([a-f0-9]{12})/)?.[1] ?? code; };
globalThis.WebSocket = class {
  constructor() {
    setImmediate(() => {
      this.emit(10, '', {heartbeat_interval: 40000});
      this.emit(0, 'READY', {});
      assert.ok(code);
      const event = {group_openid:'group',author:{member_openid:'user'},content:code};
      this.emit(0, 'GROUP_MESSAGE_CREATE', {...event,author:{member_openid:'other'}});
      this.emit(0, 'GROUP_MESSAGE_CREATE', {...event,mentions:[{is_you:true}]});
    });
  }
  emit(op,t,d) { this.onmessage({data:JSON.stringify({op,t,d})}); }
  send() {}
  close() {}
};
