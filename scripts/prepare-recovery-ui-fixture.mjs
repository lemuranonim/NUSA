// Browser regression fixture: real UI/provider components, synthetic Auth and
// HTTP adapters only. Never contacts Supabase, uses real users or sends email.
import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { root } from "./go.mjs";
const dir = path.join(root, ".data", "recovery-ui-fixture");
async function put(name, text) { const file=path.join(dir,name); await mkdir(path.dirname(file),{recursive:true}); await writeFile(file,text); }
async function copy(from,to=from) { await put(to,await readFile(path.join(root,"apps/web",from),"utf8")); }
await mkdir(dir,{recursive:true});
await put("package.json",JSON.stringify({name:"nusa-recovery-ui-fixture",private:true,version:"0.0.0",dependencies:{next:"16.4.3",react:"^19.3.1","react-dom":"^19.3.1"}},null,2));
await put("next.config.mjs",`export default {turbopack:{root:${JSON.stringify(root)}}};`);
await put("tsconfig.json",JSON.stringify({compilerOptions:{target:"ES2022",lib:["dom","esnext"],jsx:"preserve",module:"esnext",moduleResolution:"bundler",noEmit:true,skipLibCheck:true,esModuleInterop:true,strict:true},include:["**/*.ts","**/*.tsx"]}));
await copy("components/account-recovery.tsx");
await copy("components/nusa-provider.tsx");
await copy("components/localized-link.tsx");
await copy("lib/auth-actions.ts");
await copy("app/globals.css");
await copy("app/unified.css");
await put("lib/economy-types.ts","export type EconView = any;");
await put("lib/life-types.ts","export type LifeView = any;");
await put("lib/auth-client.ts",`"use client";
import type {SupabaseClient} from "@supabase/supabase-js";
let active=true, actor="fixture-player", sends=0;
const listeners=new Set<(event:string,session:any)=>void>();
export function fixtureIdentity(){return {active,actor,sends};}
export function swapFixtureIdentity(){active=true;actor=actor==="fixture-player"?"fixture-other":"fixture-player";window.dispatchEvent(new Event("nusa:changed"));}
export function clearAuthRecovery(){}
export async function authConfig(){return {local_onboarding:false};}
const provider={auth:{
 async getSession(){return {data:{session:active?{user:{id:actor}}:null},error:null};},
 onAuthStateChange(fn:any){listeners.add(fn);return {data:{subscription:{unsubscribe:()=>listeners.delete(fn)}}};},
 async getUser(){return {data:{user:active?{id:actor}:null},error:null};},
 async updateUser(){return {data:{},error:null};},
 async signOut(){active=false;for(const fn of listeners)fn("SIGNED_OUT",null);window.dispatchEvent(new Event("nusa:changed"));await new Promise(r=>setTimeout(r,120));return {error:null};},
 async resetPasswordForEmail(){sends++;window.dispatchEvent(new Event("fixture:email"));return {data:{},error:null};},
 async resend(){sends++;window.dispatchEvent(new Event("fixture:email"));return {data:{},error:null};}
}};
export async function authClient(){return provider as unknown as SupabaseClient;}
`);
await put("lib/api-client.ts",`"use client";
import {fixtureIdentity} from "./auth-client";
export async function gameFetch(url:string,_init?:RequestInit){const s=fixtureIdentity();return Response.json(url==="/v1/life"?{profile:[{region_id:"fixture-region"}],server_time:new Date().toISOString()}:{authenticated:s.active,player_id:s.active?s.actor:"",regions:[{id:"fixture-region",code:"SUMBERJATI"}]});}
`);
await put("components/fixture-probe.tsx",`"use client";
import {useEffect,useState} from "react";
import {fixtureIdentity,swapFixtureIdentity} from "../lib/auth-client";
export function Telemetry(){const [s,setS]=useState(0);useEffect(()=>{const update=()=>setS(fixtureIdentity().sends);window.addEventListener("fixture:email",update);return()=>window.removeEventListener("fixture:email",update);},[]);return <aside style={{padding:12}}>Fixture lokal — provider palsu, tanpa email nyata. Permintaan email provider: <output aria-label="Permintaan email provider">{s}</output></aside>;}
export function PrivateProbe(){const [note,setNote]=useState("");return <main className="page-content u-account"><h1>Uji isolasi pemain</h1><label>Catatan pribadi<input aria-label="Catatan pribadi" value={note} onChange={e=>setNote(e.target.value)}/></label><button onClick={swapFixtureIdentity}>Simulasikan pergantian pemain</button></main>;}
`);
await put("app/layout.tsx",`import "./globals.css";import "./unified.css";import {NusaProvider} from "../components/nusa-provider";import {Telemetry} from "../components/fixture-probe";export default function Layout({children}:{children:React.ReactNode}){return <html lang="id"><body><Telemetry/><NusaProvider>{children}</NusaProvider></body></html>;}`);
await put("app/[locale]/account/recovery/page.tsx",`import {AccountRecovery} from "../../../../components/account-recovery";export default function Page(){return <AccountRecovery update/>;}`);
await put("app/[locale]/account/forgot-password/page.tsx",`import {AccountRecovery} from "../../../../components/account-recovery";export default function Page(){return <AccountRecovery/>;}`);
await put("app/[locale]/economy/page.tsx",`import {PrivateProbe} from "../../../components/fixture-probe";export default function Page(){return <PrivateProbe/>;}`);
await put("app/v1/auth/recovery-check/route.ts",`export async function POST(r:Request){const {email}=await r.json();return email.startsWith("unknown@")?Response.json({error:{code:"ACCOUNT_NOT_REGISTERED"}},{status:404}):Response.json({data:{registered:true}});}`);
console.log(JSON.stringify({fixture:dir,port:3311,real_auth:false,real_email:false,source_components:["AccountRecovery","NusaProvider"],routes:["/id/account/recovery","/id/account/forgot-password","/id/economy"]}));
