#!/usr/bin/env node
/*
 * 컨벤션 검사 진입점. 엔진과 팩 규칙은 zstack 에서 가져온 사본이고 /zstack:sync 로 갱신한다.
 *   scripts/lint/engine.mjs        zstack       (언어 중립: baseline, 번역 동기화)
 *   scripts/lint/packs/spring.mjs  zstack spring 팩
 *   scripts/lint/packs/react.mjs   zstack react 팩
 *   scripts/lint/project-rules.mjs 이 저장소 전용 (직접 관리)
 *
 *   node scripts/lint-conventions.mjs          전체 검사
 *   node scripts/lint-conventions.mjs --list   규칙 목록
 */
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { run } from './lint/engine.mjs';
import spring from './lint/packs/spring.mjs';
import react from './lint/packs/react.mjs';
import project from './lint/project-rules.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
process.exitCode = run({ root, packs: [spring, react, project] });
