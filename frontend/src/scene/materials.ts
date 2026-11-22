import * as THREE from 'three'

/*
 * Procedural surface detail, computed on the GPU in world space (no texture files, no
 * UVs needed — works offline on every merged geometry). A tileable noise map breaks up
 * flat colours; floors additionally draw their finish pattern (epoxy, concrete slabs with
 * saw-cut joints, ceramic tiles, laminate planks) chosen per zone through `aPattern`.
 */

/** Zone kind → floor finish pattern (0 epoxy, 1 concrete slabs, 2 tiles, 3 planks). */
export const floorPattern: Record<string, number> = {
  production: 0,
  packaging: 0,
  lab: 0,
  cold_storage: 0,
  warehouse: 1,
  loading: 1,
  technical: 1,
  corridor: 1,
  other: 1,
  canteen: 2,
  server: 2,
  office: 3,
}

let noise: THREE.DataTexture | null = null

/** 256² tileable fractal value noise, generated once. */
export function noiseTexture(): THREE.DataTexture {
  if (noise) return noise
  const N = 256
  const data = new Uint8Array(N * N * 4)
  // deterministic PRNG so the look never changes between sessions
  let seed = 1337
  const rnd = () => ((seed = (seed * 16807) % 2147483647) / 2147483647)
  const octaves = [8, 16, 32, 64]
  const grids = octaves.map((g) => Array.from({ length: g * g }, rnd))
  const smooth = (t: number) => t * t * (3 - 2 * t)
  for (let y = 0; y < N; y++) {
    for (let x = 0; x < N; x++) {
      let v = 0
      let amp = 0.5
      let norm = 0
      octaves.forEach((g, o) => {
        const fx = (x / N) * g
        const fy = (y / N) * g
        const x0 = Math.floor(fx)
        const y0 = Math.floor(fy)
        const tx = smooth(fx - x0)
        const ty = smooth(fy - y0)
        const at = (i: number, j: number) => grids[o][((j + g) % g) * g + ((i + g) % g)]
        const a = at(x0, y0) + (at(x0 + 1, y0) - at(x0, y0)) * tx
        const b = at(x0, y0 + 1) + (at(x0 + 1, y0 + 1) - at(x0, y0 + 1)) * tx
        v += (a + (b - a) * ty) * amp
        norm += amp
        amp *= 0.55
      })
      const c = Math.round((v / norm) * 255)
      data.set([c, c, c, 255], (y * N + x) * 4)
    }
  }
  noise = new THREE.DataTexture(data, N, N, THREE.RGBAFormat)
  noise.wrapS = noise.wrapT = THREE.RepeatWrapping
  noise.magFilter = THREE.LinearFilter
  noise.minFilter = THREE.LinearMipmapLinearFilter
  noise.generateMipmaps = true
  noise.anisotropy = 8
  noise.needsUpdate = true
  return noise
}

interface DetailOptions {
  /** noise repeats per metre */
  scale: number
  /** ± brightness variation (0.1 = ±10 %) */
  strength: number
  /** draw zone floor patterns from the aPattern attribute */
  floor?: boolean
}

const vertexHead = /* glsl */ `
varying vec3 vDetailPos;
varying vec3 vDetailN;
#ifdef DETAIL_FLOOR
attribute float aPattern;
varying float vPattern;
#endif
`
const vertexBody = /* glsl */ `
{
  vec4 dwp = vec4(transformed, 1.0);
  vec3 dn = objectNormal;
  #ifdef USE_INSTANCING
    dwp = instanceMatrix * dwp;
    dn = mat3(instanceMatrix) * dn;
  #endif
  dwp = modelMatrix * dwp;
  vDetailPos = dwp.xyz;
  vDetailN = normalize(mat3(modelMatrix) * dn);
  #ifdef DETAIL_FLOOR
    vPattern = aPattern;
  #endif
}
`
const fragmentHead = /* glsl */ `
uniform sampler2D detailMap;
uniform float detailScale;
uniform float detailStrength;
varying vec3 vDetailPos;
varying vec3 vDetailN;
#ifdef DETAIL_FLOOR
varying float vPattern;
// anti-aliased joint line: d = distance to the nearest joint, w = half width (metres)
float joint(float d, float w, float period) {
  float fw = fwidth(d);
  float l = 1.0 - smoothstep(w, w + fw * 1.5, d);
  return l * clamp(1.0 - fw / (period * 0.06), 0.0, 1.0); // fade before it turns into moire
}
float hash2(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
#endif
float detailNoise(vec3 p, vec3 n, float s) {
  vec3 a = abs(n);
  a /= (a.x + a.y + a.z + 1e-4);
  return texture2D(detailMap, p.yz * s).r * a.x + texture2D(detailMap, p.xz * s).r * a.y + texture2D(detailMap, p.xy * s).r * a.z;
}
`
const fragmentColor = /* glsl */ `
{
  float dn = detailNoise(vDetailPos, vDetailN, detailScale) * 0.65 + detailNoise(vDetailPos, vDetailN, detailScale * 5.3) * 0.35;
  diffuseColor.rgb *= 1.0 + (dn - 0.5) * 2.0 * detailStrength;
  #ifdef DETAIL_FLOOR
    vec2 p = vDetailPos.xz;
    float line = 0.0;
    if (vPattern < 0.5) {
      // epoxy: fine quartz speckle
      float sp = texture2D(detailMap, p * 2.7).r;
      diffuseColor.rgb *= 0.97 + 0.07 * smoothstep(0.62, 0.7, sp);
    } else if (vPattern < 1.5) {
      // concrete slabs 6 m with saw-cut joints, slight slab-to-slab tone change
      vec2 g = abs(fract(p / 6.0 - 0.5) - 0.5) * 6.0;
      line = joint(min(g.x, g.y), 0.012, 6.0);
      diffuseColor.rgb *= 0.95 + 0.1 * hash2(floor(p / 6.0));
    } else if (vPattern < 2.5) {
      // ceramic tiles 0.6 m with grout
      vec2 g = abs(fract(p / 0.6 - 0.5) - 0.5) * 0.6;
      line = joint(min(g.x, g.y), 0.004, 0.6);
      diffuseColor.rgb *= 0.97 + 0.06 * hash2(floor(p / 0.6));
    } else {
      // laminate planks 1.2 x 0.2 m, staggered rows, per-plank tone
      float row = floor(p.y / 0.2);
      float px = p.x / 1.2 + fract(row * 0.37);
      vec2 g = vec2(abs(fract(px - 0.5) - 0.5) * 1.2, abs(fract(p.y / 0.2 - 0.5) - 0.5) * 0.2);
      line = joint(min(g.x, g.y), 0.002, 0.2);
      diffuseColor.rgb *= 0.9 + 0.18 * hash2(vec2(row, floor(px)));
      float grain = texture2D(detailMap, vec2(p.x * 0.4, p.y * 9.0)).r;
      diffuseColor.rgb *= 0.94 + 0.12 * grain;
    }
    diffuseColor.rgb *= 1.0 - line * 0.4;
  #endif
}
`
const floorRoughness = /* glsl */ `
#include <roughnessmap_fragment>
#ifdef DETAIL_FLOOR
  // glossy epoxy reflects the hall lights, concrete and tiles stay matte
  roughnessFactor = vPattern < 0.5 ? 0.32 : vPattern < 1.5 ? 0.86 : vPattern < 2.5 ? 0.45 : 0.6;
#endif
`

/** Adds world-space procedural detail to a standard material (in place) and returns it. */
export function withDetail<T extends THREE.MeshStandardMaterial>(mat: T, o: DetailOptions): T {
  const tex = noiseTexture()
  if (o.floor) mat.defines = { ...(mat.defines ?? {}), DETAIL_FLOOR: '' }
  mat.onBeforeCompile = (shader) => {
    shader.uniforms.detailMap = { value: tex }
    shader.uniforms.detailScale = { value: o.scale }
    shader.uniforms.detailStrength = { value: o.strength }
    shader.vertexShader = shader.vertexShader
      .replace('#include <common>', '#include <common>\n' + vertexHead)
      .replace('#include <project_vertex>', '#include <project_vertex>\n' + vertexBody)
    shader.fragmentShader = shader.fragmentShader
      .replace('#include <common>', '#include <common>\n' + fragmentHead)
      .replace('#include <color_fragment>', '#include <color_fragment>\n' + fragmentColor)
      .replace('#include <roughnessmap_fragment>', floorRoughness)
  }
  mat.customProgramCacheKey = () => `detail:${o.scale}:${o.strength}:${o.floor ? 1 : 0}`
  return mat
}
