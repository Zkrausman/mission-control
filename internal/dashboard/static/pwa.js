"use strict";
(function(){
  const guidance=document.getElementById("install-guide");
  const button=document.getElementById("install-app");
  let prompt=null;
  function standalone(){return matchMedia("(display-mode: standalone)").matches||navigator.standalone===true}
  function update(){guidance.hidden=standalone();button.hidden=!prompt||standalone()}
  window.addEventListener("beforeinstallprompt",event=>{
    event.preventDefault();prompt=event;update();
  });
  button.addEventListener("click",async()=>{
    if(!prompt)return;
    const request=prompt;prompt=null;update();
    try{await request.prompt();await request.userChoice}catch{}
  });
  window.addEventListener("appinstalled",()=>{prompt=null;update()});
  matchMedia("(display-mode: standalone)").addEventListener("change",update);
  update();
  if(window.isSecureContext&&"serviceWorker" in navigator){
    navigator.serviceWorker.register("/sw.js",{scope:"/",updateViaCache:"none"}).catch(()=>{
      const note=document.getElementById("install-state");
      if(note)note.textContent="Install support is unavailable in this browser. You can still open the private dashboard online.";
    });
  }
})();
