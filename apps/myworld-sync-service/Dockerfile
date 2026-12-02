FROM mcr.microsoft.com/playwright:v1.44.0-jammy

WORKDIR /app

COPY apps/myworld-sync-service/package*.json ./
RUN npm install --omit=dev

COPY apps/myworld-sync-service/ .

EXPOSE 3001
CMD ["node", "server.js"]
