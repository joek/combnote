import type { Picture } from '../data/photos'

/** Longest side in pixels. Mites on a board can still be counted at this size. */
const pictureSize = 2560
const thumbnailSize = 480
const avatarSize = 480

/** Scales a picture down, so that less has to be stored and sent. This also turns it
 * upright and drops embedded data such as the location. */
export async function toPicture(file: File): Promise<Picture> {
  const image = await createImageBitmap(file)
  try {
    const scaled = (size: number, quality: number) => {
      const scale = Math.min(1, size / Math.max(image.width, image.height))
      const [width, height] = [image.width, image.height].map((n) => Math.max(1, Math.round(n * scale))) as [number, number]
      return draw(image, [0, 0, image.width, image.height], width, height, quality)
    }
    return {
      image: await scaled(pictureSize, 0.85),
      thumbnail: await scaled(thumbnailSize, 0.8),
      takenAt: new Date(file.lastModified).toISOString(),
    }
  } finally {
    image.close()
  }
}

/** Cuts the middle out of a picture and scales it down. */
export async function toSquare(file: Blob): Promise<Blob> {
  const image = await createImageBitmap(file)
  try {
    const side = Math.min(image.width, image.height)
    const size = Math.min(avatarSize, side)
    return await draw(image, [(image.width - side) / 2, (image.height - side) / 2, side, side], size, size, 0.9)
  } finally {
    image.close()
  }
}

type Part = [x: number, y: number, width: number, height: number]

function draw(image: ImageBitmap, part: Part, width: number, height: number, quality: number): Promise<Blob> {
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  const context = canvas.getContext('2d')!
  context.fillStyle = '#fff' // JPEG has no transparency
  context.fillRect(0, 0, width, height)
  context.imageSmoothingQuality = 'high'
  context.drawImage(image, ...part, 0, 0, width, height)
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('the image could not be created'))), 'image/jpeg', quality),
  )
}
