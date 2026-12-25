/**
 * @파일명 : auto-start
 * @설명 : Windows 시작 때 자동 실행을 앱이 스스로 등록할지, 지금 켜져 있는지를 정한다.
 */
/*
 * recorded: settings.json 의 autoStart(적은 적이 없으면 undefined). item: Windows 에 있는 이 앱의 등록(없으면 undefined).
 * 처음 켰을 때 한 번만 스스로 등록한다. 그 뒤로 Windows(작업 관리자, 설정)에서 끄거나 지운 것은 다시 켜지 않는다.
 */
export const shouldRegisterAutoStart = (recorded, item) => recorded === undefined && !item;

/* 등록이 있어도 Windows 에서 꺼 두면 켜진 것이 아니다 */
export const isAutoStartOn = (item) => item?.enabled === true;
