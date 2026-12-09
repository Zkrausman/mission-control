import {StrictMode} from "react";
import {createRoot} from "react-dom/client";
import {CacheProvider} from "@emotion/react";
import createCache from "@emotion/cache";
import App from "./App.tsx";

// The staged Go preview route replaces the placeholder with a per-response
// nonce. Standalone Vite development has no nonce-based CSP.
const value=document.querySelector<HTMLMetaElement>('meta[name="mc-style-nonce"]')?.content;
const nonce=value&&value!=="MISSION_CONTROL_STYLE_NONCE"?value:undefined;
const cache=createCache({key:"mission",nonce});
const root=document.getElementById("root");
if(!root)throw Error("Preview root unavailable");
createRoot(root).render(<StrictMode><CacheProvider value={cache}><App/></CacheProvider></StrictMode>);
