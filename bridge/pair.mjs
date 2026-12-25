import {randomBytes} from 'node:crypto';
import {readFileSync,appendFileSync} from 'node:fs';
const {id,secret,sandbox}=JSON.parse(readFileSync(0,'utf8'));
const code=randomBytes(6).toString('hex');
const gateway=sandbox?'沙箱网关':'正式网关';
function note(event) {
  try { appendFileSync(new URL('../logs/pairing.log',import.meta.url),new Date().toISOString()+' '+gateway+' '+event+'\n',{mode:0o600}); }catch{}
}
note('start');
let stage='向 QQ 申请登录';
async function request(url,opts){
  const r=await fetch(url,{...opts,redirect:'error',signal:AbortSignal.timeout(15000)});
  if(!r.ok)throw Error('HTTP '+r.status);
  return r.json();
}
function fail(reason){
  note('failed '+stage);
  console.error(stage+'失败。'+reason);
  process.exit(1);
}
try{
  const {access_token}=await request('https://bots.qq.com/app/getAppAccessToken',{
    method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({appId:id,clientSecret:secret})
  });
  if(!access_token)fail('请检查 AppID 和 AppSecret。');
  stage='获取 QQ 网关地址';
  const base=sandbox?'sandbox.api.sgroup.qq.com':'api.sgroup.qq.com';
  const token='QQBot '+access_token;
  const {url}=await request('https://'+base+'/gateway/bot',{headers:{Authorization:token}});
  const target=new URL(url);
  if(target.protocol!=='wss:' || !target.hostname.endsWith('.qq.com'))fail('网关地址未经确认。');
  stage='建立 QQ 长连接';
  const ws=new WebSocket(target);
  let seq=null, ready=false, sawGroup=false, sawAck=false;
  const send=(op,d)=>ws.send(JSON.stringify({op,d}));
  const deadline=setTimeout(()=>fail('请检查网络或 WebSocket 权限。'),25000);
  ws.onclose=e=>fail('QQ 断开连接，代码 '+e.code+'。请核对机器人和沙箱设置。');
  ws.onerror=()=>fail('请检查网络。');
  ws.onmessage=({data})=>{
    try{
      const {op,t,s,d}=JSON.parse(data);
      if(s!=null)seq=s;
      if(op===10){
        send(2,{token,intents:33554432,shard:[0,1]});
        setInterval(()=>send(1,seq),Math.max(5000,Number(d.heartbeat_interval)||40000));
      }
      if(op===11&&!sawAck){sawAck=true;note('heartbeat-ack');}
      if(op===9||op===7)fail('请核对应用权限、环境和连接数量。');
      if(op!==0)return;
      if(t==='READY'&&!ready){
        clearTimeout(deadline);ready=true;stage='群配对';note('ready');
        console.error('已连接 QQ '+gateway+'。请在 3 分钟内从测试群的成员列表选中 @机器人，接着在同一条消息里发送下方配对码（只发码也可以）。\n\n配对 '+code+'\n\n不要转发。配对时群里没有回复，请看这里，收到后还要在本机输入 y 确认。');
        setTimeout(()=>{if(!sawGroup){
          note('no-group-after-30s');
          console.error(sandbox?'尚未收到群 @ 事件。普通群请重开向导并选 2（正式网关）。':'尚未收到群 @ 事件。请从群成员列表选择 @机器人。若已发过，可私聊机器人发“测试”检查连接，然后再回群发码。');
        }},30000);
        setTimeout(()=>fail(sawGroup?'配对码没有匹配，请重开向导并使用新码。':'3 分钟内未收到群 @ 事件。请核对测试群与机器人接收设置，然后重新配对。'),180000);
      }
      if(!ready)return;
      if(t==='GROUP_MESSAGE_CREATE' && !d.mentions?.some(m=>m.is_you===true) &&
         !String(d.content||'').includes('<@'+id+'>') && !String(d.content||'').includes('<@!'+id+'>'))return;
      if(t==='C2C_MESSAGE_CREATE'){
        note('direct');console.error('收到了私聊。请到测试群里 @机器人 发送配对码。');return;
      }
      if(t!=='GROUP_AT_MESSAGE_CREATE'&&t!=='GROUP_MESSAGE_CREATE')return;
      sawGroup=true;note('group-at');
      const text=String(d.content??'').normalize('NFKC')
        .replace(/[\s\u200b-\u200d\ufeff]/gu,'')
        .replace(/^<@!?[^>]+>/,'').replace(/^配对:?/,'').toLowerCase();
      if(text!==code){
        console.error('已收到群 @，但配对码不匹配。请用本窗口最新的 12 位码，不要附加其他文字。');return;
      }
      const group=d.group_openid, member=d.author?.member_openid;
      if(![group,member].every(v=>typeof v==='string'&&/^[\w-]{1,160}$/.test(v)))fail('未收到有效的群和成员标识。');
      note('matched');ws.onclose=null;
      ws.close();
      process.stdout.write(JSON.stringify({group,member}),()=>process.exit(0));
    }catch{fail('QQ 事件格式异常。');}
  };
}catch(e){
  fail(/^HTTP \d+$/.test(e.message)?e.message+'，请核对凭据、群聊权限和沙箱设置。':'检查网络、凭据和平台设置后重试。');
}
