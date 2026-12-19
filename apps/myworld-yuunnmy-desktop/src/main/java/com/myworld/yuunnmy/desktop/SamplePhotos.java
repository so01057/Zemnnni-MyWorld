package com.myworld.yuunnmy.desktop;

import javax.imageio.ImageIO;
import java.awt.Color;
import java.awt.Graphics2D;
import java.awt.image.BufferedImage;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.stream.Stream;

/**
 * @작성자 : zemnnni
 * @파일명 : SamplePhotos
 * @작성일 : 2026-12-19
 * @설명 : 초안의 image 블록마다 단색 사진을 만든다. 실제 사진은 쓰지 않는다.
 */
public final class SamplePhotos {

    private static final Color[] COLORS = {
            new Color(0xE5, 0x73, 0x73), new Color(0x64, 0xB5, 0xF6), new Color(0x81, 0xC7, 0x84),
            new Color(0xFF, 0xD5, 0x4F), new Color(0xBA, 0x68, 0xC8)
    };

    private SamplePhotos() {
    }

    /** @return 파일 이름 → 만든 파일 경로 */
    public static Map<String, Path> write(Draft draft, Path dir) throws IOException {
        Files.createDirectories(dir);
        Map<String, Path> photos = new LinkedHashMap<>();
        int index = 0;
        for (Draft.Block block : draft.blocks()) {
            if (!"image".equals(block.type())) {
                continue;
            }
            Path file = dir.resolve(block.file());
            String format = block.file().toLowerCase().endsWith(".png") ? "png" : "jpg";
            BufferedImage image = new BufferedImage(960, 720, BufferedImage.TYPE_INT_RGB);
            Graphics2D g = image.createGraphics();
            g.setColor(COLORS[index % COLORS.length]);
            g.fillRect(0, 0, image.getWidth(), image.getHeight());
            g.dispose();
            if (!ImageIO.write(image, format, file.toFile())) {
                throw new IOException(format + " 사진을 쓸 수 없습니다.");
            }
            photos.put(block.file(), file);
            index++;
        }
        return photos;
    }

    /** 만든 단색 사진과 폴더를 지운다. */
    public static void delete(Path dir) throws IOException {
        if (dir == null || !Files.isDirectory(dir)) {
            return;
        }
        try (Stream<Path> files = Files.list(dir)) {
            for (Path file : files.toList()) {
                Files.deleteIfExists(file);
            }
        }
        Files.deleteIfExists(dir);
    }
}
