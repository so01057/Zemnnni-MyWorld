package com.zemnnni.gateway.filter;

import io.netty.util.NetUtil;
import org.springframework.http.server.reactive.ServerHttpRequest;
import org.springframework.http.server.reactive.ServerHttpRequestDecorator;
import reactor.netty.http.server.HttpServerRequest;

import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.net.UnknownHostException;
import java.util.HexFormat;
import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : ClientAddress
 * @작성일 : 2026-12-26
 * @설명 : 요청 수를 셀 클라이언트 주소. 앞단(Traefik)이 요청마다 덮어쓰는 X-Real-Ip 하나만 믿고, X-Forwarded-For와 Forwarded는 읽지 않는다.
 *        X-Real-Ip가 없거나 주소 하나가 아니면 연결한 상대의 주소를 쓴다. ServerHttpRequest.getRemoteAddress()는 쿠버네티스에서
 *        X-Forwarded-For로 바뀐 값일 수 있어(Spring Boot가 전달 머리 처리를 켠다) 연결 자체의 주소를 읽는다.
 *        IPv6는 한 사용자가 /64를 통째로 받으므로 앞 64비트로 센다.
 *
 * @param key    세는 단위
 * @param masked 로그에 남기는 값(IPv4는 끝자리, IPv6는 앞 48비트 뒤를 가린다)
 */
record ClientAddress(String key, String masked) {

    static final String HEADER_REAL_IP = "X-Real-Ip";

    private static final ClientAddress UNKNOWN = new ClientAddress("unknown", "unknown");
    private static final int IPV4_BYTES = 4;

    static ClientAddress of(final ServerHttpRequest request) {
        List<String> realIps = request.getHeaders().getOrEmpty(HEADER_REAL_IP);
        byte[] address = realIps.size() == 1 ? parse(realIps.get(0).trim()) : null;
        return address != null ? of(address) : ofPeer(request);
    }

    private static ClientAddress ofPeer(final ServerHttpRequest request) {
        Object nativeRequest = ServerHttpRequestDecorator.getNativeRequest(request);
        SocketAddress peer = nativeRequest instanceof HttpServerRequest serverRequest ? serverRequest.connectionRemoteAddress() : null;
        return peer instanceof InetSocketAddress inet && inet.getAddress() != null ? of(inet.getAddress().getAddress()) : UNKNOWN;
    }

    private static ClientAddress of(final byte[] address) {
        if (address.length == IPV4_BYTES) {
            String network = (address[0] & 0xff) + "." + (address[1] & 0xff) + "." + (address[2] & 0xff) + ".";
            return new ClientAddress(network + (address[3] & 0xff), network + "*");
        }
        HexFormat hex = HexFormat.of();
        String site = hex.formatHex(address, 0, 2) + ":" + hex.formatHex(address, 2, 4) + ":" + hex.formatHex(address, 4, 6) + ":";
        return new ClientAddress(site + hex.formatHex(address, 6, 8), site + "*");
    }

    /* 글자로 적힌 주소만 읽는다(이름 조회를 하지 않는다). IPv4를 담은 IPv6(::ffff:a.b.c.d)는 IPv4로 본다. 주소가 아니면 null */
    private static byte[] parse(final String value) {
        byte[] bytes = NetUtil.createByteArrayFromIpAddressString(value);
        if (bytes == null) {
            return null;
        }
        try {
            return InetAddress.getByAddress(bytes).getAddress();
        } catch (UnknownHostException e) {
            return null;
        }
    }
}
