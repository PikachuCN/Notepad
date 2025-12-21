
import { Elysia, t } from 'elysia';
import { staticPlugin } from '@elysiajs/static';
import sharp from 'sharp';
import path from 'path';

import { existsSync, mkdirSync } from 'fs';

const UPLOAD_DIR = 'updata';
const MAX_FILE_SIZE_MB = 20;

// Ensure the upload directory exists before starting the server.
if (!existsSync(UPLOAD_DIR)) {
    console.log(`'${UPLOAD_DIR}' directory not found. Creating it...`);
    mkdirSync(UPLOAD_DIR, { recursive: true });
}

// Helper function to get a safe filename
const getSafeFileName = (id: string) => id.replace(/[^a-zA-Z0-9]/g, '') + '.txt';

const app = new Elysia()
  // Serve static files from the 'updata' directory
  .use(staticPlugin({
    assets: UPLOAD_DIR,
    prefix: `/${UPLOAD_DIR}`,
  }))
  // Serve static files from the root directory (for index.html)
  .use(staticPlugin({
    assets: './',
    prefix: '/',
  }))

  // GET /note/:noteId - 获取笔记内容
  .get('/note/:noteId', async ({ params: { noteId } }) => {
    const fileName = getSafeFileName(noteId);
    const filePath = path.join(UPLOAD_DIR, fileName);
    const file = Bun.file(filePath);
    if (await file.exists()) {
      return file;
    }
    return new Response('', { status: 404 });
  })

  // POST /save - 保存笔记内容
  .post('/save', async ({ body }) => {
    const { noteId, content } = body;
    if (typeof noteId !== 'string' || typeof content !== 'string') {
      return { success: false, error: 'Invalid input' };
    }
    const fileName = getSafeFileName(noteId);
    const filePath = path.join(UPLOAD_DIR, fileName);
    await Bun.write(filePath, content);
    return { success: true };
  }, {
    body: t.Object({
      noteId: t.String(),
      content: t.String(),
    })
  })

  // POST /upload/paste - 处理粘贴的图片
  .post('/upload/paste', async ({ body }) => {
      const { image } = body;
      if (typeof image !== 'string' || !image.startsWith('data:image')) {
          return { success: false, error: 'Invalid image data' };
      }

      const [, data] = image.split(',');
      const buffer = Buffer.from(data, 'base64');
      const fileName = `${Date.now()}.jpg`;
      const filePath = path.join(UPLOAD_DIR, fileName);

      try {
          await sharp(buffer)
              .jpeg({ quality: 80 })
              .toFile(filePath);
          return { success: true, url: `${UPLOAD_DIR}/${fileName}` };
      } catch (error) {
          console.error(error);
          return { success: false, error: 'Image processing failed' };
      }
  }, {
      body: t.Object({
          image: t.String()
      })
  })

  // POST /upload/file - 处理文件上传
  .post('/upload/file', async ({ body: { file } }) => {
    if (!file || !(file instanceof Blob)) {
        return { success: false, error: 'No file uploaded' };
    }

    if (file.size > MAX_FILE_SIZE_MB * 1024 * 1024) {
        return { success: false, error: `File size cannot exceed ${MAX_FILE_SIZE_MB}MB` };
    }

    const fileBuffer = await file.arrayBuffer();
    const originalFileName = file.name || 'untitled';
    const extension = path.extname(originalFileName).toLowerCase().substring(1);

    // 处理图片
    const imageExtensions = ['jpg', 'jpeg', 'png', 'gif', 'webp'];
    if (imageExtensions.includes(extension)) {
        const newFileName = `${Date.now()}.jpg`;
        const filePath = path.join(UPLOAD_DIR, newFileName);
        try {
            await sharp(fileBuffer)
                .jpeg({ quality: 80 })
                .toFile(filePath);
            return {
                success: true,
                url: `${UPLOAD_DIR}/${newFileName}`,
                filename: `${path.basename(originalFileName, path.extname(originalFileName))}.jpg`
            };
        } catch (error) {
            console.error(error);
            return { success: false, error: 'Image processing failed' };
        }
    }

    // 处理其他允许的文件
    const allowedExtensions = ['txt', 'pdf', 'doc', 'docx', 'xls', 'xlsx', 'zip', 'rar', '7z'];
    if (!allowedExtensions.includes(extension)) {
        return { success: false, error: 'File type not allowed' };
    }

    const newFileName = `${Date.now()}.${extension}`;
    const filePath = path.join(UPLOAD_DIR, newFileName);

    try {
        await Bun.write(filePath, fileBuffer);
        return { success: true, url: `${UPLOAD_DIR}/${newFileName}`, filename: originalFileName };
    } catch (error) {
        console.error(error);
        return { success: false, error: 'Failed to save file' };
    }
  }, {
      body: t.Object({
          file: t.File()
      })
  })

  .listen(3000);

console.log(`Elysia is running at http://${app.server?.hostname}:${app.server?.port}`);
