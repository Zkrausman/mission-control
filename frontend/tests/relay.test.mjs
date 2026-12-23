import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {createHash} from "node:crypto";
import {PRESETS,MODE_COLORS,DEFAULT_APPEARANCE,normalizeAppearance,choosePreset,appearanceMode,validColors,contrast,luminance,persistAppearance,readAppearance,APPEARANCE_KEY} from "../src/relay.ts";
import {FONT_HASHES} from "../scripts/font-assets.mjs";
test("Carbon standard is the safe default; all seven approved palettes qualify",()=>{
 assert.deepEqual(normalizeAppearance(null),DEFAULT_APPEARANCE);
 assert.deepEqual(normalizeAppearance({preset:"Carbon",surface:"#000000",accent:"#fff000",compact:true}),DEFAULT_APPEARANCE);
 assert.deepEqual(Object.keys(PRESETS),["Carbon","Phosphor","Ember","Ultraviolet","Glacier","Parchment","Porcelain"]);
 for(const p of Object.values(PRESETS)){assert.ok(validColors(p.surface,p.accent));assert.ok(luminance(p.surface)<.075||luminance(p.surface)>=.65);assert.ok(contrast(p.surface,p.accent)>=4.5)}
});
test("all seven themes keep text and focus contrast across both surfaces",()=>{
 for(const name of Object.keys(PRESETS)){
  const p=choosePreset(name,DEFAULT_APPEARANCE),colors=MODE_COLORS[appearanceMode(p)];
  for(const [background,foreground,label] of [[p.surface,colors.textPrimary,"primary text on surface"],[p.surface,colors.textSecondary,"secondary text on surface"],[colors.canvas,colors.textPrimary,"primary text on canvas"],[colors.canvas,colors.textSecondary,"secondary text on canvas"]])
   assert.ok(contrast(background,foreground)>=4.5,`${name}: ${label} must meet 4.5:1`);
  assert.ok(contrast(p.surface,p.accent)>=4.5,`${name}: button label contrast must meet 4.5:1`);
  assert.ok(contrast(p.surface,p.accent)>=3,`${name}: focus ring must contrast with its card surface`);
  assert.ok(contrast(colors.canvas,p.accent)>=3,`${name}: focus ring must contrast with the page canvas`);
 }
});
test("custom color preview requires bounded hex, dark surface and accessible accent",()=>{
 assert.equal(validColors("#ffffff","#000000"),true);assert.equal(validColors("#888888","#ffffff"),false);assert.equal(validColors("#201f21","#222222"),false);
 assert.equal(validColors("url(example)","#ffffff"),false);
 assert.equal(validColors("#151617","#ffffff"),true);
 assert.deepEqual(normalizeAppearance({preset:"Custom",surface:"#151617",accent:"#FFFFFF",compact:true,query:"synthetic private field"}),{preset:"Custom",surface:"#151617",accent:"#ffffff",compact:true});
});
test("preset selection preserves density; only display values enter storage",()=>{
 const p=choosePreset("Ember",{...DEFAULT_APPEARANCE,compact:true});assert.equal(p.compact,true);
 const data=new Map();globalThis.localStorage={getItem:k=>data.get(k)??null,setItem:(k,v)=>data.set(k,v)};
 try{assert.equal(persistAppearance({...p,query:"synthetic private field"}),true);assert.deepEqual(readAppearance(),p);assert.deepEqual(Object.keys(JSON.parse(data.get(APPEARANCE_KEY))).sort(),["accent","compact","preset","surface"])}
 finally{delete globalThis.localStorage}
});
test("licensed font files match the approved hashes and carry complete OFL notices",()=>{
 for(const [font,hash] of Object.entries(FONT_HASHES)){
  const data=readFileSync(new URL("../src/fonts/"+font+".woff2",import.meta.url));
  assert.equal(data.subarray(0,4).toString(),"wOF2");assert.equal(createHash("sha256").update(data).digest("hex"),hash);
  const notice=readFileSync(new URL("../public/preview-font-licenses/"+font+".txt",import.meta.url),"utf8");
  assert.ok(notice.includes("SIL Open Font License, Version 1.1"));assert.ok(notice.includes("TERMINATION"));
 }
});

test("exact approved light palettes are persistent and mode follows the selected surface",()=>{
 for(const [name,surface,accent] of [["Parchment","#fffbef","#794600"],["Porcelain","#f5faff","#195794"]]){
  const p=choosePreset(name,DEFAULT_APPEARANCE);assert.deepEqual(p,{preset:name,surface,accent,compact:false});assert.equal(appearanceMode(p),"light");assert.deepEqual(normalizeAppearance(p),p);
 }
 assert.equal(appearanceMode(DEFAULT_APPEARANCE),"dark");
 assert.equal(appearanceMode(normalizeAppearance({preset:"Custom",surface:"#fafafa",accent:"#222222",compact:true})),"light");
});

test("root stylesheet explicitly qualifies both selected native color schemes",()=>{
 const css=readFileSync(new URL("../src/preview.css",import.meta.url),"utf8");
 assert.match(css,/:root\[data-relay-mode="light"\]\{color-scheme:light/);
 assert.match(css,/:root\[data-relay-mode="dark"\]\{color-scheme:dark/);
});

test("appearance controls expose selected state, focus and the mobile palette grid",()=>{
 const theme=readFileSync(new URL("../src/theme.ts",import.meta.url),"utf8");
 const picker=readFileSync(new URL("../src/RelayAppearance.tsx",import.meta.url),"utf8");
 const css=readFileSync(new URL("../src/preview.css",import.meta.url),"utf8");
 assert.match(theme,/colors=MODE_COLORS\[mode\],canvas=colors\.canvas/);
 assert.match(theme,/text:\{primary:colors\.textPrimary,secondary:colors\.textSecondary\}/);
 assert.match(theme,/primary:\{main:accent,contrastText:surface\}/);
 assert.match(theme,/minHeight:40/);
 assert.match(theme,/&:focus-visible":\{outline:"3px solid "\+accent,outlineOffset:"2px"\}/);
 assert.match(picker,/aria-pressed=\{prefs\.preset===name\}/);
 assert.match(picker,/aria-label=\{"Change appearance · "\+props\.prefs\.preset\}/);
 assert.match(picker,/aria-labelledby="relay-picker-heading"/);
 assert.match(css,/\.relay-palettes\{display:grid;grid-template-columns:repeat\(5,minmax\(0,1fr\)\)/);
 assert.match(css,/@media\(max-width:620px\)[\s\S]*?\.relay-palettes\{grid-template-columns:repeat\(3,minmax\(0,1fr\)\)\}/);
});

test("larger product marks preserve the source alpha geometry and follow the theme accent",()=>{
 const css=readFileSync(new URL("../src/preview.css",import.meta.url),"utf8");
 const app=readFileSync(new URL("../src/App.tsx",import.meta.url),"utf8");
 assert.match(app,/<span className="relay-mark" aria-hidden="true"\/>/);
 assert.match(css,/\.relay-mark\{height:46px;width:46px;flex:none;display:block;background-color:var\(--accent\);mask:url\("\/preview-icons\/icon-192\.png"\) center\/contain no-repeat;mask-mode:alpha\}/);
 assert.match(css,/@media\(max-width:620px\)[\s\S]*?\.relay-mark\{width:34px;height:34px\}/);
 const legacy=new URL("../../internal/dashboard/static/",import.meta.url);
 const rootCss=readFileSync(new URL("styles.css",legacy),"utf8"),rootHtml=readFileSync(new URL("index.html",legacy),"utf8");
 // The four-tab dashboard uses a themed inline radar instead of the legacy mask.
 const fleetCss=readFileSync(new URL("fleet-dashboard.css",legacy),"utf8");
 assert.match(rootHtml,/<span class="dashboard-mark" aria-hidden="true"><svg viewBox="0 0 32 32" fill="none"><circle cx="16" cy="16" r="11"\/><circle cx="16" cy="16" r="4"\/>/);
 assert.match(fleetCss,/\.dashboard-mark \{[^}]*width: 42px;[^}]*height: 42px;[^}]*color: var\(--green\)/);
 assert.match(fleetCss,/\.dashboard-mark svg \{[^}]*stroke: currentColor/);
 assert.match(fleetCss,/\.dashboard-mark \{ width: 36px; height: 36px;/);
 assert.match(rootCss,/\.brand-mark \{ flex:none; width:40px; height:40px; display:block; background-color:var\(--accent\); mask:url\("\/icons\/icon-192\.png"\) center\/contain no-repeat; mask-mode:alpha \}/);
 assert.match(rootCss,/@media\(min-width:761px\) and \(max-width:1100px\) \{ \.brand \{margin-left:0;margin-right:0;gap:8px;font-size:15px\}/);
 assert.match(rootCss,/@media\(max-width:760px\)[\s\S]*?\.brand-mark \{width:36px;height:36px\}/);
});
