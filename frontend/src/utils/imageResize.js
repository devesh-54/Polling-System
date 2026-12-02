const MAX_DIMENSION = 800
const MAX_BYTES = 290 * 1024 // safely under the 300 KB backend limit

async function compressCanvasToFile(canvas, sourceType) {
  const outputType = sourceType === 'image/png' ? 'image/webp' : sourceType
  const qualities = [0.85, 0.72, 0.58, 0.42]

  for (const q of qualities) {
    const blob = await canvasToBlob(canvas, outputType, q)
    if (blob && blob.size <= MAX_BYTES) {
      return new File([blob], 'upload.webp', { type: blob.type })
    }
  }

  // Final fallback with JPEG at lower quality
  const fallback = await canvasToBlob(canvas, 'image/jpeg', 0.35)
  if (!fallback || fallback.size > MAX_BYTES) {
    throw new Error('Image is still over 300 KB after compression. Please pick a smaller image.')
  }
  return new File([fallback], 'upload.jpg', { type: 'image/jpeg' })
}

export async function resizeAndCompressImage(file) {
  const allowed = ['image/png', 'image/jpeg', 'image/webp']
  if (!allowed.includes(file.type)) {
    throw new Error('Please choose a PNG, JPEG, or WebP image.')
  }

  const img = await loadImage(file)
  let { width, height } = img
  if (width > MAX_DIMENSION || height > MAX_DIMENSION) {
    const scale = Math.min(MAX_DIMENSION / width, MAX_DIMENSION / height)
    width = Math.max(1, Math.round(width * scale))
    height = Math.max(1, Math.round(height * scale))
  }

  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  const ctx = canvas.getContext('2d')
  ctx.drawImage(img, 0, 0, width, height)

  return compressCanvasToFile(canvas, file.type)
}

export async function cropSquareAndCompressImage(file, size = 512) {
  const allowed = ['image/png', 'image/jpeg', 'image/webp']
  if (!allowed.includes(file.type)) {
    throw new Error('Please choose a PNG, JPEG, or WebP image.')
  }

  const img = await loadImage(file)
  const side = Math.min(img.width, img.height)
  const sx = Math.max(0, Math.floor((img.width - side) / 2))
  const sy = Math.max(0, Math.floor((img.height - side) / 2))

  const canvas = document.createElement('canvas')
  canvas.width = size
  canvas.height = size
  const ctx = canvas.getContext('2d')
  ctx.drawImage(img, sx, sy, side, side, 0, 0, size, size)

  return compressCanvasToFile(canvas, file.type)
}

function loadImage(file) {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file)
    const img = new Image()
    img.onload = () => {
      URL.revokeObjectURL(url)
      resolve(img)
    }
    img.onerror = () => {
      URL.revokeObjectURL(url)
      reject(new Error('Could not read image file.'))
    }
    img.src = url
  })
}

function canvasToBlob(canvas, type, quality) {
  return new Promise((resolve) => {
    canvas.toBlob((blob) => resolve(blob), type, quality)
  })
}
