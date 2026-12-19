"""The single web page. No external files, fonts or scripts, so it works with no internet."""

PAGE = """<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>clipon</title>
<style>
body{font:16px system-ui,sans-serif;margin:0;display:flex;flex-direction:column;height:100vh;
background:#111;color:#eee}
header{padding:.6rem 1rem;background:#1b1b1b;font-size:.85rem;color:#aaa}
#log{flex:1;overflow:auto;padding:1rem}
.m{margin:.4rem 0;padding:.5rem .8rem;border-radius:10px;max-width:85%;white-space:pre-wrap}
.u{background:#2d5bd1;margin-left:auto}.b{background:#262626}.n{font-size:.75rem;color:#888}
form{display:flex;gap:.5rem;padding:.6rem;background:#1b1b1b}
input{flex:1;padding:.6rem;border-radius:8px;border:0;font-size:1rem}
button{padding:.6rem 1rem;border:0;border-radius:8px;background:#2d5bd1;color:#fff;font-size:1rem}
</style></head><body>
<header id="status">clipon: starting&hellip;</header>
<div id="log"></div>
<form id="f"><input id="t" autocomplete="off" placeholder="Say something" autofocus>
<button>Send</button></form>
<script>
const token=new URLSearchParams(location.search).get("token")||"";
const session=Math.random().toString(36).slice(2);
const log=document.getElementById("log");
function add(text,cls,note){
  const d=document.createElement("div");d.className="m "+cls;d.textContent=text;
  if(note){const n=document.createElement("div");n.className="n";
    n.textContent=note;d.appendChild(n);}
  log.appendChild(d);log.scrollTop=log.scrollHeight;}
async function api(path,body){
  const r=await fetch(path,{method:body?"POST":"GET",
    headers:{"Content-Type":"application/json","X-Clipon-Token":token},
    body:body?JSON.stringify(body):undefined});
  if(!r.ok)throw new Error("HTTP "+r.status);return r.json();}
api("/api/status").then(s=>{document.getElementById("status").textContent=
  "clipon | mode: "+s.mode+" | notes: "+s.offline_notes;}).catch(()=>{
  document.getElementById("status").textContent="clipon | locked (add ?token=... to the URL)";});
document.getElementById("f").onsubmit=async e=>{
  e.preventDefault();const t=document.getElementById("t");const v=t.value.trim();if(!v)return;
  t.value="";add(v,"u");
  try{const r=await api("/api/chat",{message:v,session});
    add(r.reply,"b",r.brain+(r.note?" - "+r.note:""));}
  catch(err){add("Error: "+err.message,"b");}};
</script></body></html>
"""
