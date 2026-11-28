// Actual application components, synthetic transport only. No users or emails.
import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { root } from "./go.mjs";
const dir = path.join(root, ".data", "social-ui-fixture");
async function put(name, text) { const p=path.join(dir,name); await mkdir(path.dirname(p),{recursive:true}); await writeFile(p,text); }
async function copy(name) { await put(name,await readFile(path.join(root,"apps/web",name),"utf8")); }
await put("package.json",JSON.stringify({name:"nusa-social-ui-fixture",private:true,version:"0.0.0"}));
await put("next.config.mjs",`export default {turbopack:{root:${JSON.stringify(root)}}};`);
await put("tsconfig.json",JSON.stringify({compilerOptions:{target:"ES2022",lib:["dom","esnext"],jsx:"preserve",module:"esnext",moduleResolution:"bundler",noEmit:true,skipLibCheck:true,esModuleInterop:true,strict:true},include:["**/*.ts","**/*.tsx"]}));
for (const name of ["components/community-dashboard.tsx","components/nusa-provider.tsx","components/localized-link.tsx","lib/social-types.ts","lib/social-connections.ts","lib/use-page-anchor.ts","app/globals.css","app/unified.css"]) await copy(name);
await put("lib/economy-types.ts","export type EconView = any;");
await put("lib/life-types.ts","export type LifeView = any;");
await put("lib/api-client.ts",`"use client";
const actor="11111111-1111-4111-8111-111111111111", target="22222222-2222-4222-8222-222222222222";
let following=false, pending:any=null;
export const stats={economy:0,life:0,social:0,messages:0,posts:0,receipts:[] as any[],backgroundSocial:0,abortedSocial:0};
function changed(){window.dispatchEvent(new Event("fixture:network"));}
function wait(ms:number,signal?:AbortSignal|null){return new Promise<void>((resolve,reject)=>{if(signal?.aborted){reject(new DOMException("Aborted","AbortError"));return;}const abort=()=>{clearTimeout(timer);reject(new DOMException("Aborted","AbortError"));};const timer=setTimeout(()=>{signal?.removeEventListener("abort",abort);resolve();},ms);signal?.addEventListener("abort",abort,{once:true});});}
function view(){return {actor_id:actor,server_now:new Date().toISOString(),wallet_minor:2000,
 rules:{version:"fixture",minimum_members:3,officer_days:7,daily_reputation_cap:10,residency_cooldown_seconds:86400},
 profile:[{actor_id:actor,name:"Pemain Uji",bio:"",allow_dm:true,region_id:"region",region_name:"Sumberjati",neighborhood_id:"rt",rt_name:"RT 001",rw_id:"rw",rw_name:"RW 001",started_at:"2026-10-01T00:00:00Z",holds_office:false}],
 people:[{id:target,name:"Tetangga Uji",region_name:"Sumberjati",bio:""}],
 relationships:following?[{source_id:actor,target_id:target,kind:"follow",source_name:"Pemain Uji",target_name:"Tetangga Uji"}]:[],
 friend_requests:pending?[pending]:[],spaces:[{id:"room",kind:"neighborhood",name:"RT 001"}],regions:[{id:"region",name:"Sumberjati",code:"SUMBERJATI"}],
 neighborhoods:[{id:"rt",region_id:"region",parent_id:"rw",name:"RT 001",unit_type:"rt"}],reputation:[],reputation_sources:[],organizations:[],events:[],templates:[],labor_jobs:[],contributions:[],indicators:[],cohorts:[],notifications:[],news:[],reports:[],inventory:[],owned_businesses:[]};}
export async function gameFetch(input:RequestInfo|URL,init:RequestInit={}){
 const url=String(input), method=init.method||"GET";
 if(method==="POST"){
  stats.posts++;const start=performance.now();changed();setTimeout(()=>window.dispatchEvent(new Event("nusa:refresh")),100);await wait(800,init.signal);
  const fail=window.location.search.includes("case=error");
  if(fail){stats.receipts.push({path:url,post_ms:Math.round(performance.now()-start),rejected:true});changed();return Response.json({error:"forbidden"},{status:403});}
  const body=JSON.parse(String(init.body||"{}"));let result:any;
  if(url.endsWith("/follows")){following=body.active;result={following};}
  else if(url.endsWith("/friend-requests")){pending={id:"44444444-4444-4444-8444-444444444444",source_id:actor,target_id:target,source_name:"Pemain Uji",target_name:"Tetangga Uji",status:"pending"};result=pending;}
  else throw Error("unexpected fixture command");
  stats.receipts.push({path:url,post_ms:Math.round(performance.now()-start),ack_at:performance.now(),expected:url.endsWith("/follows")?(following?"Berhenti mengikuti":"Ikuti"):"Permintaan tertunda",economy_at_ack:stats.economy,life_at_ack:stats.life});changed();return Response.json(result);
 }
 if(url==="/v1/economy"){stats.economy++;changed();await wait(stats.posts?2000:60,init.signal);return Response.json({authenticated:true,player_id:actor,identity_provider:"supabase",csrf_token:"synthetic-csrf",regions:[{id:"region",code:"SUMBERJATI",name:"Sumberjati"}]});}
 if(url==="/v1/life"){stats.life++;changed();await wait(stats.posts?2000:60,init.signal);return Response.json({profile:[{region_id:"region"}],server_time:new Date().toISOString()});}
 if(url==="/v1/social"){stats.social++;if(stats.posts)stats.backgroundSocial++;const snapshot=view();changed();try{await wait(stats.posts?4000:40,init.signal);}catch(e){stats.abortedSocial++;changed();throw e;}return Response.json(snapshot);}
 if(url.includes("/messages")){stats.messages++;changed();return Response.json([]);}
 throw Error("unexpected fixture read: "+url);
}
`);
await put("components/fixture-telemetry.tsx",`"use client";
import {useEffect,useState} from "react";import {stats} from "../lib/api-client";
export function Telemetry(){const [value,setValue]=useState("{}");useEffect(()=>{const update=()=>setValue(JSON.stringify(stats));window.addEventListener("fixture:network",update);update();const observer=new MutationObserver(()=>{const receipt=stats.receipts.at(-1);if(!receipt||receipt.rejected||receipt.ui_after_ack_ms!==undefined)return;const found=[...document.querySelectorAll("button,span")].some(e=>e.textContent?.trim()===receipt.expected);if(found&&!document.querySelector('button[aria-busy="true"]')){receipt.ui_after_ack_ms=Math.round(performance.now()-receipt.ack_at);receipt.economy_at_ui=stats.economy;receipt.life_at_ui=stats.life;update();}});observer.observe(document.body,{subtree:true,childList:true,attributes:true});return()=>{observer.disconnect();window.removeEventListener("fixture:network",update);};},[]);return <aside style={{padding:12,background:"#e9efe3"}}><strong>Uji lokal — data dan jaringan sintetis</strong><pre aria-label="Hasil pengukuran UI" style={{whiteSpace:"pre-wrap",fontSize:12}}>{value}</pre></aside>;}
`);
await put("app/layout.tsx",`import "./globals.css";import "./unified.css";import {NusaProvider} from "../components/nusa-provider";import {Telemetry} from "../components/fixture-telemetry";export default function Layout({children}:{children:React.ReactNode}){return <html lang="id"><body><Telemetry/><NusaProvider>{children}</NusaProvider></body></html>;}`);
await put("app/[locale]/community/page.tsx",`import {Suspense} from "react";import {CommunityDashboard} from "../../../components/community-dashboard";export default function Page(){return <Suspense fallback={<p>Menghubungkan…</p>}><CommunityDashboard/></Suspense>;}`);
console.log(JSON.stringify({fixture:dir,port:3312,actual_components:["NusaProvider","CommunityDashboard"],background_social_delay_ms:4000,real_auth:false,real_game_mutations:false}));
