package com.zemnnni.gateway.filter;

import io.lettuce.core.SocketOptions;
import io.lettuce.core.resource.ClientResources;
import io.lettuce.core.resource.DefaultClientResources;
import io.lettuce.core.resource.EpollProvider;
import io.lettuce.core.resource.Transports;
import io.netty.channel.EventLoopGroup;
import io.netty.channel.epoll.EpollEventLoopGroup;
import io.netty.channel.nio.NioEventLoopGroup;
import io.netty.resolver.dns.DnsAddressResolverGroup;
import io.netty.resolver.dns.SingletonDnsServerAddressStreamProvider;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.data.redis.connection.lettuce.LettuceClientConfiguration;

import java.io.IOException;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.ByteBuffer;
import java.time.Duration;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayRedisConfigTest
 * @작성일 : 2026-12-27
 * @설명 : Redis 연결이 끊긴 것을 더 빨리 알아채는 설정 검증 (T-132)
 */
class GatewayRedisConfigTest {

    private static final int DNS_HEADER = 12;
    private static final int TYPE_A = 1;

    private final GatewayRedisConfig config = new GatewayRedisConfig();

    @Test
    @DisplayName("epoll이 있으면 tcpUserTimeout과 keepAlive를 모두 넣고 연결 제한 2초는 그대로다")
    void socketOptionsWithEpoll() {
        SocketOptions options = GatewayRedisConfig.socketOptions(true);

        assertThat(options.isEnableTcpUserTimeout()).isTrue();
        assertThat(options.getTcpUserTimeout().getTcpUserTimeout()).isEqualTo(Duration.ofSeconds(5));
        assertCommon(options);
    }

    @Test
    @DisplayName("epoll이 없으면 tcpUserTimeout만 건너뛴다")
    void socketOptionsWithoutEpoll() {
        SocketOptions options = GatewayRedisConfig.socketOptions(false);

        assertThat(options.isEnableTcpUserTimeout()).isFalse();
        assertCommon(options);
    }

    @Test
    @DisplayName("클라이언트 설정에 지금 환경의 소켓 설정이 들어간다")
    void clientUsesSocketOptions() {
        LettuceClientConfiguration.LettuceClientConfigurationBuilder builder = LettuceClientConfiguration.builder();
        config.redisFailFast().customize(builder);

        SocketOptions options = builder.build().getClientOptions().orElseThrow().getSocketOptions();

        assertThat(options.isEnableTcpUserTimeout()).isEqualTo(EpollProvider.isAvailable());
        assertCommon(options);
    }

    @Test
    @DisplayName("클라이언트가 기본 DNS 대신 기억하지 않는 DNS를 쓴다")
    void clientUsesFreshAddress() {
        ClientResources.Builder builder = ClientResources.builder();
        config.redisFreshAddress().customize(builder);
        ClientResources resources = builder.build();
        try {
            assertThat(resources.addressResolverGroup())
                    .isInstanceOf(DnsAddressResolverGroup.class)
                    .isNotSameAs(DefaultClientResources.DEFAULT_ADDRESS_RESOLVER_GROUP);
        } finally {
            resources.shutdown(0, 0, TimeUnit.SECONDS).awaitUninterruptibly();
        }
    }

    @Test
    @DisplayName("찾은 주소를 기억하지 않는다")
    void resolvesAgain() throws Exception {
        EventLoopGroup loops = Transports.eventLoopGroupClass() == EpollEventLoopGroup.class
                ? new EpollEventLoopGroup(1) : new NioEventLoopGroup(1);
        try (DatagramSocket dns = new DatagramSocket(0, InetAddress.getLoopbackAddress());
             DnsAddressResolverGroup resolvers = new DnsAddressResolverGroup(GatewayRedisConfig.uncachedDns()
                     .nameServerProvider(new SingletonDnsServerAddressStreamProvider(
                             new InetSocketAddress(InetAddress.getLoopbackAddress(), dns.getLocalPort()))))) {
            Thread.ofVirtual().start(() -> answer(dns));

            assertThat(resolve(resolvers, loops)).isEqualTo("127.0.0.1");
            assertThat(resolve(resolvers, loops)).isEqualTo("127.0.0.2");
        } finally {
            loops.shutdownGracefully(0, 0, TimeUnit.SECONDS).sync();
        }
    }

    private static void assertCommon(final SocketOptions options) {
        assertThat(options.getConnectTimeout()).isEqualTo(Duration.ofSeconds(2));
        assertThat(options.isKeepAlive()).isTrue();
        assertThat(options.getKeepAlive().getIdle()).isEqualTo(Duration.ofSeconds(5));
        assertThat(options.getKeepAlive().getInterval()).isEqualTo(Duration.ofSeconds(2));
        assertThat(options.getKeepAlive().getCount()).isEqualTo(3);
    }

    private static String resolve(final DnsAddressResolverGroup resolvers, final EventLoopGroup loops) throws Exception {
        InetSocketAddress found = resolvers.getResolver(loops.next())
                .resolve(InetSocketAddress.createUnresolved("redis.example.test.", 6379)).get();
        return found.getAddress().getHostAddress();
    }

    /* A 질문마다 끝자리가 하나씩 커지는 주소를 TTL 600초로 답하고, 다른 질문에는 빈 답을 준다 */
    private static void answer(final DatagramSocket dns) {
        byte lastOctet = 0;
        byte[] buffer = new byte[512];
        while (!dns.isClosed()) {
            try {
                DatagramPacket query = new DatagramPacket(buffer, buffer.length);
                dns.receive(query);
                int end = DNS_HEADER;
                while (buffer[end] != 0) {
                    end += buffer[end] + 1;
                }
                boolean isA = ByteBuffer.wrap(buffer).getShort(end + 1) == TYPE_A;
                int questionEnd = end + 5;
                ByteBuffer reply = ByteBuffer.allocate(512);
                reply.put(buffer, 0, 2).putShort((short) 0x8180).putShort((short) 1).putShort((short) (isA ? 1 : 0)).putInt(0);
                reply.put(buffer, DNS_HEADER, questionEnd - DNS_HEADER);
                if (isA) {
                    lastOctet++;
                    reply.putShort((short) 0xC00C).putShort((short) TYPE_A).putShort((short) 1).putInt(600).putShort((short) 4)
                            .put(new byte[]{127, 0, 0, lastOctet});
                }
                dns.send(new DatagramPacket(reply.array(), reply.position(), query.getSocketAddress()));
            } catch (IOException e) {
                dns.close();
            }
        }
    }
}
