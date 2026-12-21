import {mountTickets} from "./tickets.js";

let dispose;
function clearTickets(){
 dispose?.();
 dispose=undefined;
}
function showTickets(){
 clearTickets();
 const root=document.getElementById("ticket-sequence");
 if(!root||!state.view)return;
 const {snapshot,stale,refresh_state}=state.view;
 dispose=mountTickets(root,{linear:snapshot.linear,generatedAt:snapshot.generated_at,stale,refreshState:refresh_state});
}
window.addEventListener("mission-view-rendered",showTickets);
window.addEventListener("mission-view-cleared",clearTickets);
if(state.view)showTickets();
