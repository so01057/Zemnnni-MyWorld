#!/usr/bin/env node
/*
 * electron-builder 가 실행 파일과 설치 파일에 넣을 아이콘(build/icon.png)을 그린다.
 * npm run dist 가 먼저 부른다. 결과물은 커밋하지 않는다(.gitignore).
 */
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { appIconPng } from '../src/lib/icon.js';

const out = join(dirname(fileURLToPath(import.meta.url)), '..', 'build', 'icon.png');
mkdirSync(dirname(out), { recursive: true });
writeFileSync(out, appIconPng(512));
console.log(`아이콘을 만들었다: ${out}`);
