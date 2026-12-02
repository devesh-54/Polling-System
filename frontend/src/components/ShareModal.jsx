import { useRef, useState } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import { FaWhatsapp, FaXTwitter, FaSlack } from 'react-icons/fa6'
import { Check, Code2, Copy, Download, Link2, Share2, X } from 'lucide-react'
import { useModalFocus } from '../hooks/useModalFocus'
import { buildShareUrls } from '../utils/shareLinks'

function svgToPngBlob(svgEl) {
  return new Promise((resolve, reject) => {
    if (!svgEl) {
      reject(new Error('QR element missing'))
      return
    }
    const serializer = new XMLSerializer()
    const svgStr = serializer.serializeToString(svgEl)
    const svgBlob = new Blob([svgStr], { type: 'image/svg+xml;charset=utf-8' })
    const objectUrl = URL.createObjectURL(svgBlob)
    const img = new Image()
    img.onload = () => {
      const pad = 24
      const size = 256
      const canvas = document.createElement('canvas')
      canvas.width = size + pad * 2
      canvas.height = size + pad * 2
      const ctx = canvas.getContext('2d')
      ctx.fillStyle = '#ffffff'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
      ctx.drawImage(img, pad, pad, size, size)
      URL.revokeObjectURL(objectUrl)
      canvas.toBlob((blob) => {
        if (blob) resolve(blob)
        else reject(new Error('Could not render PNG'))
      }, 'image/png')
    }
    img.onerror = () => {
      URL.revokeObjectURL(objectUrl)
      reject(new Error('Could not load QR SVG'))
    }
    img.src = objectUrl
  })
}

export default function ShareModal({ open, onClose, url, question, closed = false }) {
  const [copiedUrl, setCopiedUrl] = useState(false)
  const [qrStatus, setQrStatus] = useState('')
  const [tileStatus, setTileStatus] = useState('')
  const cardRef = useRef(null)
  const qrWrapRef = useRef(null)
  useModalFocus(open, cardRef, onClose)

  if (!open) return null

  function flashState(setter, value = true) {
    setter(value)
    setTimeout(() => setter(typeof value === 'boolean' ? false : ''), 1800)
  }

  function copyLink() {
    navigator.clipboard?.writeText(url)
    flashState(setCopiedUrl, true)
  }

  async function handleDownloadQR() {
    try {
      const svgEl = qrWrapRef.current?.querySelector('svg')
      const blob = await svgToPngBlob(svgEl)
      const downloadUrl = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = downloadUrl
      a.download = 'livepoll-qr.png'
      a.click()
      URL.revokeObjectURL(downloadUrl)
      flashState(setQrStatus, 'downloaded')
    } catch {
      flashState(setQrStatus, 'error')
    }
  }

  async function handleCopyQR() {
    try {
      const svgEl = qrWrapRef.current?.querySelector('svg')
      const blob = await svgToPngBlob(svgEl)
      if (typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) {
        await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })])
        flashState(setQrStatus, 'copied')
      } else {
        copyLink()
        flashState(setQrStatus, 'copied')
      }
    } catch {
      copyLink()
      flashState(setQrStatus, 'copied')
    }
  }

  function handleCopySlack() {
    const text = question ? `${question}\n${url}` : url
    navigator.clipboard?.writeText(text)
    flashState(setTileStatus, 'slack')
  }

  function handleCopyEmbed() {
    const snippet = `<iframe src="${url}" width="100%" height="520" frameborder="0" title="${(
      question || 'LivePoll'
    ).replace(/"/g, '&quot;')}"></iframe>`
    navigator.clipboard?.writeText(snippet)
    flashState(setTileStatus, 'embed')
  }

  async function handleNativeShare() {
    if (typeof navigator !== 'undefined' && typeof navigator.share === 'function') {
      try {
        await navigator.share({
          title: question || 'LivePoll',
          text: question || 'Vote on this live poll',
          url,
        })
      } catch {
        // User cancelled native share sheet
      }
      return
    }
    copyLink()
  }

  const shareUrls = buildShareUrls(url, question)

  return (
    <div
      className="modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label="Share this poll"
      onClick={onClose}
    >
      <div ref={cardRef} className="modal-card share-modal" onClick={(e) => e.stopPropagation()}>
        <div className="share-modal-head">
          <div className="share-modal-title-group">
            <div className="share-modal-title-row">
              <h2 className="share-modal-title">Share this poll</h2>
              <span className={`share-status-pill ${closed ? 'closed' : 'live'}`}>
                <span className="share-status-dot" aria-hidden="true" />
                {closed ? 'Closed' : 'Live'}
              </span>
            </div>
            {question && <p className="share-modal-sub">{question}</p>}
          </div>
          <button
            type="button"
            className="share-close-btn"
            aria-label="Close"
            onClick={onClose}
          >
            <X size={18} aria-hidden="true" />
          </button>
        </div>

        <div className="share-qr-section">
          <div ref={qrWrapRef} className="share-qr-card">
            <QRCodeSVG value={url} size={160} bgColor="#ffffff" fgColor="#111827" />
          </div>
          <p className="share-qr-caption">Point camera to vote instantly</p>
          <div className="share-qr-actions">
            <button type="button" className="share-qr-action-btn" onClick={handleDownloadQR}>
              <Download size={13} aria-hidden="true" />
              <span>{qrStatus === 'downloaded' ? 'Saved PNG' : 'Download PNG'}</span>
            </button>
            <span className="share-qr-sep" aria-hidden="true">
              •
            </span>
            <button type="button" className="share-qr-action-btn" onClick={handleCopyQR}>
              {qrStatus === 'copied' ? (
                <Check size={13} aria-hidden="true" />
              ) : (
                <Copy size={13} aria-hidden="true" />
              )}
              <span>{qrStatus === 'copied' ? 'QR copied' : 'Copy QR'}</span>
            </button>
          </div>
        </div>

        <div className="share-field-block">
          <label className="share-section-label" htmlFor="share-poll-url-input">
            POLL URL
          </label>
          <div className="share-url-box">
            <Link2 size={15} className="share-url-icon" aria-hidden="true" />
            <input
              id="share-poll-url-input"
              className="share-url-input"
              readOnly
              value={url}
              onFocus={(e) => e.target.select()}
              aria-label="Poll share URL"
            />
            <button type="button" className="share-copy-btn" onClick={copyLink}>
              {copiedUrl ? 'Copied' : 'Copy'}
            </button>
          </div>
        </div>

        <div className="share-field-block">
          <span className="share-section-label">QUICK SHARE</span>
          <div className="share-quick-grid">
            <a
              href={shareUrls.whatsapp}
              target="_blank"
              rel="noopener noreferrer"
              aria-label="Share on WhatsApp"
              className="share-quick-tile tile-whatsapp"
            >
              <span className="share-quick-circle circle-whatsapp" aria-hidden="true">
                <FaWhatsapp size={16} />
              </span>
              <span className="share-quick-name">WhatsApp</span>
            </a>

            <a
              href={shareUrls.x}
              target="_blank"
              rel="noopener noreferrer"
              aria-label="Share on X"
              className="share-quick-tile tile-x"
            >
              <span className="share-quick-circle circle-x" aria-hidden="true">
                <FaXTwitter size={15} />
              </span>
              <span className="share-quick-name">X</span>
            </a>

            <button
              type="button"
              onClick={handleCopySlack}
              aria-label="Copy poll link for Slack"
              className="share-quick-tile tile-slack"
            >
              <span className="share-quick-circle circle-slack" aria-hidden="true">
                <FaSlack size={15} />
              </span>
              <span className="share-quick-name">
                {tileStatus === 'slack' ? 'Copied!' : 'Slack'}
              </span>
            </button>

            <button
              type="button"
              onClick={handleCopyEmbed}
              aria-label="Copy embed code"
              className="share-quick-tile tile-embed"
            >
              <span className="share-quick-circle circle-embed" aria-hidden="true">
                <Code2 size={15} />
              </span>
              <span className="share-quick-name">
                {tileStatus === 'embed' ? 'Copied!' : 'Embed'}
              </span>
            </button>
          </div>
        </div>

        <button type="button" className="share-device-btn" onClick={handleNativeShare}>
          <Share2 size={15} aria-hidden="true" />
          <span>Share via device options</span>
        </button>
      </div>
    </div>
  )
}
