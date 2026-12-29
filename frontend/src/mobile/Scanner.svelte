<script lang="ts">
  import { t } from '../lib/i18n'
  import Icon from '../lib/ui/Icon.svelte'

  // Reads the QR code the desktop shows in All servers → Send to phone
  // (internal/handoff), through the webview's camera; the frames stay on
  // the phone. Only the phone build loads it.
  let {
    onresult,
    onclose,
    title = t.mobile.scanTitle,
    hint = t.mobile.scanHint,
  }: {
    onresult: (base64: string) => void
    onclose: () => void
    /** What is being scanned; the servers' code from All servers by default. */
    title?: string
    hint?: string
  } = $props()

  let video = $state<HTMLVideoElement>()
  let error = $state('')

  $effect(() => {
    const el = video
    if (!el) return
    let stream: MediaStream | undefined
    let frame = 0
    let stopped = false
    const canvas = document.createElement('canvas')
    const g = canvas.getContext('2d', { willReadFrequently: true })

    void (async () => {
      try {
        const { default: jsQR } = await import('jsqr')
        stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: 'environment' },
          audio: false,
        })
        if (stopped) return stream.getTracks().forEach((tr) => tr.stop())
        el.srcObject = stream
        await el.play()
        const scan = () => {
          if (stopped || !g) return
          const w = Math.min(720, el.videoWidth)
          const h = Math.round((el.videoHeight * w) / (el.videoWidth || 1))
          if (w > 0 && h > 0) {
            canvas.width = w
            canvas.height = h
            g.drawImage(el, 0, 0, w, h)
            const code = jsQR(g.getImageData(0, 0, w, h).data, w, h, {
              inversionAttempts: 'dontInvert',
            })
            if (code && code.binaryData.length > 0) {
              stopped = true
              onresult(btoa(String.fromCharCode(...code.binaryData)))
              return
            }
          }
          frame = requestAnimationFrame(scan)
        }
        frame = requestAnimationFrame(scan)
      } catch {
        error = t.mobile.scanNoCamera
      }
    })()

    return () => {
      stopped = true
      cancelAnimationFrame(frame)
      stream?.getTracks().forEach((tr) => tr.stop())
    }
  })
</script>

<div class="scanner" role="dialog" aria-modal="true" aria-label={title}>
  <video bind:this={video} playsinline muted></video>
  <div class="frame" aria-hidden="true"></div>
  <div class="bar">
    <strong>{title}</strong>
    <small>{error || hint}</small>
  </div>
  <!-- A button, not a submit: the scanner can open inside the server form. -->
  <button type="button" class="close" aria-label={t.window.close} onclick={onclose}>
    <Icon name="close" size={18} strokeWidth={2.4} />
  </button>
</div>

<style>
  .scanner {
    position: fixed;
    inset: 0;
    z-index: 100;
    background: #000;
    color: #fff;
  }

  video {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .frame {
    position: absolute;
    left: 50%;
    top: 45%;
    width: min(70vw, 300px);
    aspect-ratio: 1;
    translate: -50% -50%;
    border: 3px solid rgba(255, 255, 255, 0.85);
    border-radius: 24px;
    box-shadow: 0 0 0 100vmax rgba(0, 0, 0, 0.45);
  }

  .bar {
    position: absolute;
    left: 20px;
    right: 20px;
    bottom: calc(var(--sab, 0px) + 40px);
    display: flex;
    flex-direction: column;
    gap: 6px;
    text-align: center;
  }

  .close {
    position: absolute;
    top: calc(var(--sat, 0px) + 14px);
    right: 14px;
    display: flex;
    padding: 10px;
    border: 0;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.18);
    color: #fff;
  }
</style>
