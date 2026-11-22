import { useEffect, useMemo } from 'react'
import { useFrame, useThree } from '@react-three/fiber'
import * as THREE from 'three'
import { EffectComposer } from 'three/examples/jsm/postprocessing/EffectComposer.js'
import { RenderPass } from 'three/examples/jsm/postprocessing/RenderPass.js'
import { GTAOPass } from 'three/examples/jsm/postprocessing/GTAOPass.js'
import { UnrealBloomPass } from 'three/examples/jsm/postprocessing/UnrealBloomPass.js'
import { OutputPass } from 'three/examples/jsm/postprocessing/OutputPass.js'

/**
 * Renders the frame. High quality: MSAA HDR target → GTAO ambient occlusion (contact
 * shadows in corners, under machines and racks) → bloom on HDR emitters only (LEDs,
 * light panels; threshold > 1) → tone mapping + sRGB. Low quality: plain render.
 * Also publishes draw calls / triangles of the whole frame on the canvas (E2E reads them).
 */
export function PostFX({ enabled }: { enabled: boolean }) {
  const gl = useThree((s) => s.gl)
  const scene = useThree((s) => s.scene)
  const camera = useThree((s) => s.camera)
  const size = useThree((s) => s.size)
  const invalidate = useThree((s) => s.invalidate)

  const fx = useMemo(() => {
    if (!enabled) return null
    const target = new THREE.WebGLRenderTarget(1, 1, { type: THREE.HalfFloatType, samples: 4 })
    const composer = new EffectComposer(gl, target)
    composer.addPass(new RenderPass(scene, camera))
    const ao = new GTAOPass(scene, camera, 1, 1)
    ao.updateGtaoMaterial({ radius: 0.9, distanceExponent: 1.2, thickness: 1.5, scale: 1.25, samples: 8 })
    ao.blendIntensity = 0.85
    composer.addPass(ao)
    composer.addPass(new UnrealBloomPass(new THREE.Vector2(1, 1), 0.5, 0.4, 1.05))
    composer.addPass(new OutputPass())
    return composer
  }, [enabled, gl, scene, camera])

  useEffect(() => {
    if (!fx) return
    // effects run at 1x pixel ratio at most: the expensive passes stay cheap on HiDPI screens
    fx.setPixelRatio(Math.min(1, gl.getPixelRatio()))
    fx.setSize(size.width, size.height)
    invalidate()
  }, [fx, size.width, size.height, gl, invalidate])
  useEffect(() => () => fx?.dispose(), [fx])

  // priority 1: this callback owns rendering of every frame
  useFrame(() => {
    gl.info.autoReset = false
    gl.info.reset()
    if (fx) fx.render()
    else gl.render(scene, camera)
    const i = gl.info.render
    gl.domElement.dataset.calls = String(i.calls)
    gl.domElement.dataset.triangles = String(i.triangles)
    gl.domElement.dataset.quality = fx ? 'high' : 'normal'
  }, 1)
  return null
}
