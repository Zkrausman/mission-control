"use strict";
// Targeted synthetic browser acceptance. Run with node tests/fleet-dashboard-browser.cjs.
const assert=require("node:assert/strict"),{spawn}=require("node:child_process");
const fs=require("node:fs"),os=require("node:os"),path=require("node:path");
const {startServer}=require("./fleet-dashboard-fixture-server.cjs");
const sleep=ms=>new Promise(resolve=>setTimeout(resolve,ms));
class Protocol {
  constructor(ws){
    this.ws=ws;this.id=0;this.pending=new Map();this.errors=[];
    ws.addEventListener("message",event=>{
      const message=JSON.parse(event.data);
      if(message.id){const call=this.pending.get(message.id);if(!call)return;this.pending.delete(message.id);
        if(message.error)call.reject(Error(message.error.message));else call.resolve(message.result);return}
      if(message.method==="Runtime.exceptionThrown")this.errors.push(message.params.exceptionDetails.text);
      if(message.method==="Runtime.consoleAPICalled"&&message.params.type==="error")this.errors.push("console.error");
      if(message.method==="Log.entryAdded"&&message.params.entry.level==="error")this.errors.push(message.params.entry.text);
    });
  }
  send(method,params={}){return new Promise((resolve,reject)=>{
    const id=++this.id;this.pending.set(id,{resolve,reject});this.ws.send(JSON.stringify({id,method,params}));
  })}
  async evaluate(expression){
    const result=await this.send("Runtime.evaluate",{expression,returnByValue:true,awaitPromise:true});
    if(result.exceptionDetails)throw Error(result.exceptionDetails.text);
    return result.result.value;
  }
  async wait(expression,timeout=5000){
    const until=Date.now()+timeout;
    while(Date.now()<until){try{if(await this.evaluate(expression))return}catch{}await sleep(50)}
    throw Error("Timed out waiting for "+expression);
  }
}
async function main(){
  const server=await startServer(),profile=fs.mkdtempSync(path.join(os.tmpdir(),"mc-browser-profile-"));
  const screenshots=process.env.DASHBOARD_SCREENSHOT_DIR||fs.mkdtempSync(path.join(os.tmpdir(),"mc-dashboard-synthetic-"));
  fs.mkdirSync(screenshots,{recursive:true});
  let chrome,ws;
  try{
    const env={...process.env};
    delete env.DBUS_SESSION_BUS_ADDRESS;
    chrome=spawn(process.env.CHROME_BIN||"/usr/bin/google-chrome",[
      "--headless=new","--disable-gpu","--disable-dev-shm-usage","--no-first-run","--no-default-browser-check",
      "--disable-background-networking","--disable-extensions",
      "--remote-debugging-port=0","--user-data-dir="+profile,"about:blank"
    ],{env,stdio:["ignore","ignore","pipe"]});
    const port=await new Promise((resolve,reject)=>{
      let output="";
      const timeout=setTimeout(()=>reject(Error("Chrome did not start: "+output.slice(-500))),30000);
      chrome.stderr.on("data",chunk=>{output+=chunk;const match=output.match(/DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)/);
        if(match){clearTimeout(timeout);resolve(Number(match[1]))}});
      chrome.once("exit",code=>{clearTimeout(timeout);reject(Error("Chrome exited "+code+": "+output.slice(-500)))});
      chrome.once("error",reject);
    });
    const targets=await (await fetch("http://127.0.0.1:"+port+"/json/list")).json();
    ws=new WebSocket(targets.find(t=>t.type==="page").webSocketDebuggerUrl);
    await new Promise((resolve,reject)=>{ws.addEventListener("open",resolve,{once:true});ws.addEventListener("error",reject,{once:true})});
    const cdp=new Protocol(ws);
    for(const domain of ["Page","Runtime","Log"])await cdp.send(domain+".enable");
    const screenshot=async name=>{
      const shot=await cdp.send("Page.captureScreenshot",{format:"png",captureBeyondViewport:false});
      fs.writeFileSync(path.join(screenshots,name+".png"),Buffer.from(shot.data,"base64"));
    };
    const noOverflow=async()=>assert.ok(await cdp.evaluate('document.documentElement.scrollWidth<=document.documentElement.clientWidth'),"page overflow");
    for(const [name,width,height,mobile] of [["desktop",1280,900,false],["mobile",390,844,true]]){
      await cdp.send("Emulation.setDeviceMetricsOverride",{width,height,deviceScaleFactor:1,mobile});
      await cdp.send("Emulation.setTouchEmulationEnabled",{enabled:mobile});
      const started=Date.now();
      await cdp.send("Page.navigate",{url:server.url+"/?viewport="+name});
      await cdp.wait('location.search==="?viewport='+name+'" && !document.getElementById("dashboard-shell")?.hidden && document.querySelectorAll("#service-cards .service-card").length===4 && document.getElementById("inbox-badge")?.textContent && document.getElementById("snapshot-label")?.textContent==="Headroom normal"');
      assert.ok(Date.now()-started<5000,name+" initial render exceeded five seconds");
      assert.deepEqual(await cdp.evaluate(`(()=>{
        const badge=document.querySelector("footer #build-badge");
        return [badge.hidden,badge.textContent,badge.title,badge.getAttribute("aria-label")];
      })()`),[false,"v0.1.0-test","Commit abcdef012345","Server build v0.1.0-test, Commit abcdef012345"]);
      const layout=await cdp.evaluate('({width:innerWidth,scroll:document.documentElement.scrollWidth,viewport:document.documentElement.clientWidth,tabs:document.querySelectorAll("[role=tab]").length,overview:!document.getElementById("overview").hidden,kpis:document.querySelectorAll(".fleet-kpi").length,services:document.querySelectorAll("#service-cards .service-card").length,headingsVisible:[...document.querySelectorAll("#service-cards .service-name")].every(n=>n.getBoundingClientRect().bottom<=innerHeight)})');
      assert.equal(layout.width,width);assert.ok(layout.scroll<=layout.viewport,JSON.stringify(layout));
      assert.equal(layout.tabs,4);assert.equal(layout.kpis,4);assert.equal(layout.services,4);assert.equal(layout.overview,true);
      assert.equal(layout.headingsVisible,true,name+" service headings should fit the first viewport");
      await cdp.wait('document.querySelector("#queue-view [role=alert]")?.textContent.includes("Merge queue halted · RED_MAIN")');
      const queue=await cdp.evaluate(`(()=>{
        const panel=document.querySelector("#queue-view");
        return {text:panel.innerText, fits:[panel,...panel.querySelectorAll("*")].every(el=>!el.clientWidth||el.scrollWidth<=el.clientWidth)};
      })()`);
      for(const label of ["queue-only","0 ready and unblocked","CI not green","Bot · not applicable","Paths · no linear allowed paths contract","CI green","Paths · protected path"])
        assert.ok(queue.text.includes(label),label);
      assert.ok(queue.fits,name+" queue overflow");
      await noOverflow();
      if(process.argv.includes("--queue-only")){
        const row = '#queue-view [aria-label="Queue alerts"]';
        assert.equal(await cdp.evaluate(`document.querySelector('${row}')===null`),true);
        for(const mode of ["queue-alerts","ready"]){
          server.setMode(mode);
          await cdp.wait('!document.getElementById("refresh").disabled');
          await cdp.evaluate('document.getElementById("refresh").click()');
          await cdp.wait(mode==="ready" ? `!document.querySelector('${row}')` :
            `document.querySelectorAll('${row} .tone-bad').length===1 && document.querySelectorAll('${row} .tone-warn').length===3`);
          assert.ok(await cdp.evaluate(`[...document.querySelectorAll('${row} span')].every(el=>el.scrollWidth<=el.clientWidth)`));
          assert.ok(await cdp.evaluate('document.querySelector("#queue-view [role=alert]")?.textContent.includes("Merge queue halted")'));
          await noOverflow();
        }
        if(mobile)return;
        continue;
      }
      await screenshot(name);
      await cdp.evaluate('document.getElementById("tab-overview").focus()');
      await cdp.send("Input.dispatchKeyEvent",{type:"keyDown",key:"ArrowRight",code:"ArrowRight"});
      await cdp.send("Input.dispatchKeyEvent",{type:"keyUp",key:"ArrowRight",code:"ArrowRight"});
      await cdp.wait('!document.getElementById("inbox").hidden');
      await cdp.wait('document.querySelector("#friction-reports .friction-report-disclosure")');
      await noOverflow();
      await screenshot(name+"-inbox");
      await cdp.evaluate('document.querySelector("#friction-reports .friction-report-disclosure > summary").click()');
      assert.equal(await cdp.evaluate('document.querySelector("#friction-reports .friction-report-disclosure").open'),true);
      await cdp.evaluate('document.getElementById("friction-view-all").click()');
      await cdp.wait('document.querySelector("#friction-history-content .friction-report")');
      await cdp.evaluate('document.getElementById("friction-view-triage").click()');
      await cdp.wait('document.querySelector("#friction-current .friction-report")');
      await cdp.evaluate('document.getElementById("tab-activity").click()');
      await cdp.wait('!document.getElementById("activity").hidden');
      await noOverflow();
      await screenshot(name+"-activity");
      assert.equal(await cdp.evaluate('document.querySelectorAll("#activity-events li.activity-row").length'),15);
      await cdp.evaluate('document.getElementById("activity-show-all").click()');
      assert.ok(await cdp.evaluate('document.querySelectorAll("#activity-events li.activity-row").length>15'));
      await cdp.evaluate('document.getElementById("activity-filter").value="merge";document.getElementById("activity-filter").dispatchEvent(new Event("change"))');
      assert.equal(await cdp.evaluate('document.querySelectorAll("#activity-events li.activity-row").length'),6);
      await cdp.evaluate('location.hash="pressure-trends"');
      await cdp.wait('!document.getElementById("system").hidden && document.getElementById("pressure-trends").closest("details").open');
      await noOverflow();
      await cdp.evaluate('[...document.querySelectorAll("#system details.dashboard-details")].forEach(d=>d.open=true)');
      await noOverflow();
      await screenshot(name+"-system");
      assert.deepEqual(cdp.errors,[],name+" console errors");
      process.stdout.write(name+" "+JSON.stringify(layout)+"\n");
    }
    for(const [mode,expected,badge] of [["empty","Incomplete",""],["partial","Incomplete",""],["unavailable","Unavailable",""],["paged","100+","100+"]]){
      server.setMode(mode);
      await cdp.send("Page.navigate",{url:server.url+"/?fixture="+mode});
      await cdp.wait('!document.getElementById("dashboard-shell")?.hidden && document.getElementById("inbox-count-note")?.textContent.includes("friction")');
      if(mode==="empty")await cdp.wait('document.querySelector("#queue-view a")?.textContent.includes("Linear snapshot") && !document.querySelector("#queue-view [role=alert]")');
      if(mode==="partial"||mode==="unavailable"||mode==="paged")
        await cdp.wait('document.getElementById("inbox-count-note").textContent.toLowerCase().includes('+JSON.stringify(expected.toLowerCase())+')');
      else await cdp.wait('document.getElementById("inbox-count-note").textContent.includes("0 returned friction")');
      assert.equal(await cdp.evaluate('document.getElementById("inbox-badge").hidden?"":document.getElementById("inbox-badge").textContent'),badge);
      assert.ok(await cdp.evaluate('document.documentElement.scrollWidth<=document.documentElement.clientWidth'));
      process.stdout.write(mode+" state verified\n");
    }
    for(const [width,height,mobile] of [[1280,900,false],[390,844,true]]){
      await cdp.send("Emulation.setDeviceMetricsOverride",{width,height,deviceScaleFactor:1,mobile});
      await cdp.send("Emulation.setTouchEmulationEnabled",{enabled:mobile});
      server.setMode("stale");
      await cdp.send("Page.navigate",{url:server.url+"/?fixture=stale-"+width});
      await cdp.wait('document.getElementById("snapshot-time")?.dateTime==="2026-12-08T23:48:46Z"');
      assert.equal(await cdp.evaluate('document.getElementById("sync-time").dateTime'),"2026-12-19T03:52:09Z");
      assert.equal(await cdp.evaluate('document.getElementById("data-freshness").textContent')," · Stale");
      assert.equal(await cdp.evaluate('document.getElementById("snapshot-label").textContent'),"Stale data");
      await noOverflow();
      await cdp.evaluate('document.getElementById("refresh").click()');
      await cdp.wait('!document.getElementById("refresh").disabled');
      assert.equal(await cdp.evaluate('document.getElementById("snapshot-time").dateTime'),"2026-12-08T23:48:46Z");
      server.setMode("replacement");
      await cdp.evaluate('document.getElementById("refresh").click()');
      await cdp.wait('document.getElementById("snapshot-time").dateTime!=="2026-12-08T23:48:46Z" && !document.getElementById("refresh").disabled');
      assert.ok(await cdp.evaluate('document.getElementById("build-badge").hidden && !document.getElementById("build-badge").title'));
      const replacement=await cdp.evaluate('document.getElementById("snapshot-time").dateTime');
      assert.equal(await cdp.evaluate('document.getElementById("data-freshness").textContent'),"");
      await noOverflow();
      server.setMode("failed-replacement");
      await cdp.evaluate('document.getElementById("refresh").click()');
      await cdp.wait('document.getElementById("read-label").textContent==="Read failed"');
      assert.equal(await cdp.evaluate('document.getElementById("snapshot-time").dateTime'),replacement);
      assert.equal(await cdp.evaluate('document.getElementById("snapshot-label").textContent'),"Refresh failed");
      await noOverflow();
      server.setMode("missing-time");
      await cdp.evaluate('document.getElementById("refresh").click()');
      await cdp.wait('document.getElementById("snapshot-time").textContent==="unavailable"');
      assert.equal(await cdp.evaluate('document.getElementById("snapshot-label").textContent'),"Health unknown");
      await noOverflow();
      process.stdout.write(width+" freshness transitions verified\n");
    }
    await cdp.evaluate('window.dispatchEvent(new Event("offline"))');
    await cdp.wait('!document.getElementById("availability-screen").hidden && document.getElementById("dashboard-shell").hidden');
    assert.equal(await cdp.evaluate('document.getElementById("dashboard-shell").children.length'),0);
    assert.deepEqual(cdp.errors,[],"console errors");
    process.stdout.write("Disconnected state verified. Synthetic screenshots: "+screenshots+"\n");
  }finally{
    if(ws)ws.close();
    if(chrome){chrome.kill("SIGTERM");await sleep(300)}
    await server.close();
    fs.rmSync(profile,{recursive:true,force:true});
  }
}
main().catch(error=>{process.stderr.write(error.stack+"\n");process.exitCode=1});
