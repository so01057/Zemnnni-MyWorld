/**
 * @작성자 : jaemin.shin
 * @파일명 : StorageClient
 * @작성일 : 2026-07-08
 * @설명 : 전사 공통 오브젝트 스토리지(S3 호환) 접근 인터페이스
 */
package com.zemnnni.common.storage;

public interface StorageClient {

    /* 객체를 업로드하고 공개 접근 가능한 URL을 반환한다 */
    String upload(String key, byte[] content, String contentType);

    /* 객체를 삭제한다. 존재하지 않아도 예외를 던지지 않는다 */
    void delete(String key);

    /* 주어진 key의 공개 접근 URL을 조합해서 반환한다(네트워크 호출 없음) */
    String getPublicUrl(String key);
}
