export function buildShareUrls(url, question = '') {
  const text = question || 'Vote on this live poll'
  const encodedUrl = encodeURIComponent(url)
  const encodedText = encodeURIComponent(text)
  const whatsappText = encodeURIComponent(`${question ? `${question} ` : ''}${url}`)

  return {
    x: `https://twitter.com/intent/tweet?text=${encodedText}&url=${encodedUrl}`,
    facebook: `https://www.facebook.com/sharer/sharer.php?u=${encodedUrl}`,
    whatsapp: `https://wa.me/?text=${whatsappText}`,
    reddit: `https://www.reddit.com/submit?url=${encodedUrl}&title=${encodedText}`,
  }
}
