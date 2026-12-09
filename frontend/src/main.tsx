import {StrictMode} from "react";
import {createRoot} from "react-dom/client";
import {CacheProvider} from "@emotion/react";
import createCache from "@emotion/cache";
import App from "./App.tsx";

// Future same-origin integration must supply a per-response nonce and keep
// the existing strict CSP. The standalone preview does not change Go headers.
const nonce=document.querySelector<HTMLMetaElement>('meta[name="mc-style-nonce"]')?.content||undefined;
const cache=createCache({key:"mission",nonce});
const root=document.getElementById("root");
if(!root)throw Error("Preview root unavailable");
createRoot(root).render(<StrictMode><CacheProvider value={cache}><App/></CacheProvider></StrictMode>);
