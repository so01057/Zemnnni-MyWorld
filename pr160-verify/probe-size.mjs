import { chromium } from 'playwright';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';
const GW='http://localhost:8080'; const sink=[]; const out={};
async function api(m,p,b,t){const r=await fetch(assertLocalUrl(GW+p),{method:m,headers:{'Content-Type':'application/json',...(t?{Authorization:`Bearer ${t}`}:{})},body:b===undefined?undefined:JSON.stringify(b)});const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(p+r.status);return j.data;}
const b=await chromium.launch({args:['--host-resolver-rules=MAP zemnnni.com 0.0.0.0, MAP *.zemnnni.com 0.0.0.0']});
for (const [label,APP] of [['pr','http://localhost:5184'],['main','http://localhost:5185']]) for (const w of [1280,390]) {
const id='p160sz'+Date.now().toString(36); await api('POST','/api/v1/users',{loginId:id,password:'Screen-test-1!',nickname:'p'});
const {accessToken}=await api('POST','/api/v1/auth/login',{loginId:id,password:'Screen-test-1!'}); await api('POST','/api/v1/membership/join',undefined,accessToken);
const ctx=await newGuardedContext(b,{viewport:{width:w,height:860}},sink); const page=await ctx.newPage(); await page.goto(`${APP}/?accessToken=${accessToken}`);
const more=page.getByRole('button',{name:'더보기'}); await more.click(); await page.locator('.pf-more-item',{hasText:'앱 아이콘'}).click(); await page.waitForTimeout(600);
const icon=await page.evaluate(()=>{const r=(s)=>{const e=document.querySelector(s).getBoundingClientRect();return [Math.round(e.width),Math.round(e.height)]};return {close:r('.myworld-icon-uploader-close'),header:r('.myworld-icon-uploader-header'),dialog:r('[role=dialog]')}});
await page.keyboard.press('Escape'); await page.waitForTimeout(300);
await page.getByRole('button',{name:'회원 탈퇴'}).click(); await page.waitForTimeout(800);
const wd=await page.evaluate(()=>{const r=(s)=>{const e=document.querySelector(s).getBoundingClientRect();return [Math.round(e.width),Math.round(e.height)]};return {cancel:r('.myworld-withdrawal-cancel'),submit:r('.myworld-withdrawal-submit'),closeX:document.querySelectorAll('[role=dialog] [aria-label="닫기"]').length}});
out[`${label}-${w}`]={icon,wd}; await ctx.close();}
await b.close(); console.log(JSON.stringify(out,null,1)); console.log('prod='+sink.length);
