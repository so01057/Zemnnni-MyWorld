# electron-builder 의 NSIS 스크립트에 끼우는 부분(package.json 의 build.nsis.include).
# 제거할 때 자동 실행 등록과 이 앱의 사용자 데이터 폴더를 지운다.
# deleteAppDataOnUninstall 은 쓰지 않는다. 설치 폴더 이름과 productName 의 폴더까지 지운다.

!macro customHeader
  # 기본 제거 확인 문구를 바꾼다. 같은 이름을 두 번 정한다는 경고(6030)만 끈다
  !pragma warning push
  !pragma warning disable 6030
  LangString areYouSureToUninstall ${LANG_KOREAN} "${PRODUCT_NAME} 앱을 제거할까요?$\r$\n$\r$\n이 PC에 저장된 로그인 정보도 지워집니다. 창 위치와 자동 실행 설정도 함께 지워집니다."
  LangString areYouSureToUninstall ${LANG_ENGLISH} "Uninstall ${PRODUCT_NAME}?$\r$\n$\r$\nYour sign-in on this PC will also be removed, along with the window position and startup settings."
  !pragma warning pop
!macroend

!macro customUnInstall
  # 새 버전이나 같은 버전을 덮어 설치할 때도 옛 버전의 제거 프로그램이 돈다. 그때는 --updated 와 /KEEP_APP_DATA 가 붙고, 아무것도 지우지 않는다
  ${GetParameters} $R0
  ClearErrors
  ${GetOptions} $R0 "/KEEP_APP_DATA" $R1
  ${if} ${Errors}
  ${andIfNot} ${isUpdated}
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${APP_ID}"
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "${APP_ID}"

    # $APPDATA 가 "C:\..." 꼴이고 그 아래 폴더가 링크가 아닌 진짜 폴더(0x10, 0x400 아님)일 때만 지운다
    StrCpy $R1 $APPDATA 2 1
    StrLen $R2 $APPDATA
    ${if} $R1 == ":\"
    ${andIf} $R2 > 3
      System::Call 'kernel32::GetFileAttributesW(w "$APPDATA\myworld-notify-desktop") i .R3'
      IntOp $R4 $R3 & 0x410
      ${if} $R3 != -1
      ${andIf} $R4 = 0x10
        RMDir /r "$APPDATA\myworld-notify-desktop"
      ${endIf}
    ${endIf}
  ${endIf}
  ClearErrors
!macroend
