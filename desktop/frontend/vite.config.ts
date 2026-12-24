import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';

// Game Link 桌面前端：相对 base 便于 Wails 通过内嵌资源服务器加载；
// 开发与测试均不依赖 Wails 运行时（自动回退到 Mock 适配器）。
//
// __GAMELINK_ALLOW_MOCK__ 是编译期开关：
//   - npm run dev（serve）/ vitest（mode=test）→ true：浏览器预览与测试使用 TS Mock；
//   - npm run build（生产）→ false：生产的 frontend/dist（被 Wails exe 内嵌）不包含 Mock 适配器与演示种子数据。
//     如需独立构建带演示数据的静态站点，可显式设置 VITE_GAMELINK_ALLOW_MOCK=1。
export default defineConfig(({ command, mode }) => {
  const allowMock = command === 'serve' || mode === 'test' || process.env.VITE_GAMELINK_ALLOW_MOCK === '1';
  return {
    plugins: [react()],
    base: './',
    define: {
      __GAMELINK_ALLOW_MOCK__: JSON.stringify(allowMock),
    },
    build: {
      outDir: 'dist',
      emptyOutDir: true,
      target: 'chrome110',
      assetsInlineLimit: 4096,
      chunkSizeWarningLimit: 1600,
    },
    server: {
      host: '127.0.0.1',
      port: 5173,
      strictPort: true,
    },
    preview: {
      host: '127.0.0.1',
      port: 4173,
      strictPort: true,
    },
    test: {
      environment: 'jsdom',
      globals: true,
      setupFiles: ['./src/test/setup.ts'],
      css: false,
      include: ['src/**/*.test.{ts,tsx}'],
    },
  };
});
