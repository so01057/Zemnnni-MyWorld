package com.zemnnni.auth.global.exception;

import com.zemnnni.common.exception.ErrorCode;
import org.springframework.http.HttpStatus;

/**
 * @작성자 : zemnnni
 * @파일명 : AuthErrorCode
 * @작성일 : 2026-10-24
 * @설명 : auth(로그인·회원·관리 설정·아이콘·본인인증) 서비스 에러 코드. 문구는 messages.properties의 error.auth.{코드번호}. 한 번 배포한 코드의 의미는 바꾸지 않는다.
 */
public enum AuthErrorCode implements ErrorCode {

    LOGIN_FAILED(HttpStatus.UNAUTHORIZED, "AUTH001"),
    ACCOUNT_LOCKED(HttpStatus.UNAUTHORIZED, "AUTH002"),
    SESSION_INVALID(HttpStatus.UNAUTHORIZED, "AUTH003"),
    REFRESH_COOKIE_MISSING(HttpStatus.UNAUTHORIZED, "AUTH004"),
    SESSION_EXPIRED(HttpStatus.UNAUTHORIZED, "AUTH005"),
    REFRESH_TOKEN_REUSED(HttpStatus.UNAUTHORIZED, "AUTH006"),
    ADMIN_REQUIRED(HttpStatus.FORBIDDEN, "AUTH007"),
    OWN_ACCOUNT_ONLY(HttpStatus.FORBIDDEN, "AUTH008"),
    USER_NOT_FOUND(HttpStatus.NOT_FOUND, "AUTH009"),
    LOGIN_ID_DUPLICATED(HttpStatus.CONFLICT, "AUTH010"),
    ROLE_NOT_ALLOWED(HttpStatus.BAD_REQUEST, "AUTH011"),
    ROLE_NOT_FOUND(HttpStatus.BAD_REQUEST, "AUTH012"),
    ACCOUNT_DISABLED(HttpStatus.FORBIDDEN, "AUTH013"),
    OAUTH_USE_REGISTER(HttpStatus.BAD_REQUEST, "AUTH014"),
    OAUTH_TOKEN_REQUIRED(HttpStatus.BAD_REQUEST, "AUTH015"),
    NICKNAME_REQUIRED(HttpStatus.BAD_REQUEST, "AUTH016"),
    OAUTH_ALREADY_LINKED(HttpStatus.BAD_REQUEST, "AUTH017"),
    OAUTH_SESSION_EXPIRED(HttpStatus.GONE, "AUTH018"),
    PORTAL_SERVICE_NOT_FOUND(HttpStatus.NOT_FOUND, "AUTH019"),
    REQUIRED_FIELD_MISSING(HttpStatus.BAD_REQUEST, "AUTH020"),
    SETTING_VALUE_REQUIRED(HttpStatus.BAD_REQUEST, "AUTH021"),
    SETTING_KEY_NOT_FOUND(HttpStatus.NOT_FOUND, "AUTH022"),
    SETTING_VALUE_NOT_INTEGER(HttpStatus.BAD_REQUEST, "AUTH023"),
    SETTING_VALUE_OUT_OF_RANGE(HttpStatus.BAD_REQUEST, "AUTH024"),
    ICON_STORAGE_UNAVAILABLE(HttpStatus.SERVICE_UNAVAILABLE, "AUTH025"),
    ICON_NOT_FOUND(HttpStatus.NOT_FOUND, "AUTH026"),
    ICON_APP_UNSUPPORTED(HttpStatus.BAD_REQUEST, "AUTH027"),
    ICON_FILE_EMPTY(HttpStatus.BAD_REQUEST, "AUTH028"),
    ICON_FILE_TOO_LARGE(HttpStatus.BAD_REQUEST, "AUTH029"),
    ICON_FILE_TYPE_UNSUPPORTED(HttpStatus.BAD_REQUEST, "AUTH030"),
    ICON_FILE_UNREADABLE(HttpStatus.BAD_REQUEST, "AUTH031"),
    ICON_FILE_INVALID(HttpStatus.BAD_REQUEST, "AUTH032"),
    ICON_RESOLUTION_TOO_LOW(HttpStatus.BAD_REQUEST, "AUTH033"),
    PREFERENCE_NOT_FOUND(HttpStatus.NOT_FOUND, "AUTH034"),
    DARK_MODE_VALUE_INVALID(HttpStatus.BAD_REQUEST, "AUTH035"),
    ACCENT_COLOR_INVALID(HttpStatus.BAD_REQUEST, "AUTH036"),
    TOSS_REQUEST_FAILED(HttpStatus.BAD_GATEWAY, "AUTH037"),
    TOSS_RESULT_FAILED(HttpStatus.BAD_GATEWAY, "AUTH038"),
    TOSS_VERIFICATION_NOT_FOUND(HttpStatus.NOT_FOUND, "AUTH039"),
    TOSS_ALREADY_COMPLETED(HttpStatus.CONFLICT, "AUTH040"),
    WITHDRAWAL_PASSWORD_MISMATCH(HttpStatus.BAD_REQUEST, "AUTH041"),
    WITHDRAWAL_CONFIRM_REQUIRED(HttpStatus.BAD_REQUEST, "AUTH042"),
    THEME_MODE_VALUE_INVALID(HttpStatus.BAD_REQUEST, "AUTH043"),
    OAUTH_EMAIL_IN_USE(HttpStatus.CONFLICT, "AUTH044"),
    OAUTH_ACCOUNT_IN_USE(HttpStatus.CONFLICT, "AUTH045"),
    FIELD_TOO_LONG(HttpStatus.BAD_REQUEST, "AUTH046"),
    FIELD_CHARACTER_NOT_ALLOWED(HttpStatus.BAD_REQUEST, "AUTH047"),
    SESSION_BUSY(HttpStatus.SERVICE_UNAVAILABLE, "AUTH048"),
    FIELD_TOO_SHORT(HttpStatus.BAD_REQUEST, "AUTH049"),
    TOO_MANY_LOGIN_ATTEMPTS(HttpStatus.TOO_MANY_REQUESTS, "AUTH050"),
    OWN_ACCOUNT_CHANGE_NOT_ALLOWED(HttpStatus.CONFLICT, "AUTH051"),
    LAST_ADMIN_REQUIRED(HttpStatus.CONFLICT, "AUTH052"),
    API_KEY_LIMIT_EXCEEDED(HttpStatus.CONFLICT, "AUTH053"),
    API_KEY_NOT_FOUND(HttpStatus.NOT_FOUND, "AUTH054"),
    API_KEY_SCOPE_UNKNOWN(HttpStatus.BAD_REQUEST, "AUTH055"),
    API_KEY_CREATE_TOO_MANY(HttpStatus.TOO_MANY_REQUESTS, "AUTH056"),
    API_KEY_CREATE_UNAVAILABLE(HttpStatus.SERVICE_UNAVAILABLE, "AUTH057");

    private final HttpStatus status;
    private final String code;

    AuthErrorCode(final HttpStatus status, final String code) {
        this.status = status;
        this.code = code;
    }

    @Override
    public HttpStatus getStatus() {
        return status;
    }

    @Override
    public String getCode() {
        return code;
    }

    @Override
    public String getMessageKey() {
        return "error.auth." + code.substring("AUTH".length());
    }
}
