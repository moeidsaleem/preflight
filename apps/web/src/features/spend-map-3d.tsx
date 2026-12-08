import { OrbitControls } from '@react-three/drei'
import { Canvas, useFrame } from '@react-three/fiber'
import { useEffect, useMemo, useRef, useState } from 'react'
import * as THREE from 'three'
import type { SpendMap } from '@/api/types'
import { useTheme } from '@/lib/theme'
import { landCells } from './land-mask'

const R = 1
const toVec = (lat: number, lon: number, r = R) => {
  const la = (lat * Math.PI) / 180
  const lo = (lon * Math.PI) / 180
  return new THREE.Vector3(r * Math.cos(la) * Math.sin(lo), r * Math.sin(la), r * Math.cos(la) * Math.cos(lo))
}
const cssColor = (name: string, fallback: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback

function arcCurve(a: THREE.Vector3, b: THREE.Vector3) {
  const mid = a.clone().add(b).multiplyScalar(0.5).normalize().multiplyScalar(1 + a.distanceTo(b) * 0.42)
  return new THREE.QuadraticBezierCurve3(a, mid, b)
}

function Arc({ a, b, color, width, hot, phase }: { a: THREE.Vector3; b: THREE.Vector3; color: string; width: number; hot: boolean; phase: number }) {
  const curve = useMemo(() => arcCurve(a, b), [a, b])
  const geo = useMemo(() => new THREE.TubeGeometry(curve, 48, 0.0035 + width * 0.004, 6, false), [curve, width])
  const dot = useRef<THREE.Mesh>(null)
  useFrame(({ clock }) => { dot.current?.position.copy(curve.getPoint((clock.elapsedTime * 0.18 + phase) % 1)) })
  return (
    <group>
      <mesh geometry={geo}><meshBasicMaterial color={color} transparent opacity={hot ? 0.95 : 0.5} /></mesh>
      <mesh ref={dot}><boxGeometry args={[0.02, 0.02, 0.02]} /><meshBasicMaterial color={color} /></mesh>
    </group>
  )
}

function Globe({ data, selected, onSelect, paused }: { data: SpendMap; selected: string | null; onSelect: (id: string | null) => void; paused: boolean }) {
  const group = useRef<THREE.Group>(null)
  const { theme } = useTheme()
  const colors = useMemo(() => ({
    line: cssColor('--line', '#d3cfcb'), strong: cssColor('--line-strong', '#b1a9a0'), accent: cssColor('--accent', '#2d5167'), ink: cssColor('--text-1', '#2c2d32'),
    soft: cssColor('--accent-soft', '#b2c6d5'), surface: cssColor('--surface-2', '#faf8f4'), muted: cssColor('--text-3', '#6f675f'),
  }), [theme]) // eslint-disable-line react-hooks/exhaustive-deps
  const max = Math.max(1, ...data.sites.map((s) => s.total_usd_minor))
  const sitePos = useMemo(() => new Map(data.sites.map((s) => [s.site.id, toVec(s.site.lat, s.site.lon, R * 1.004)])), [data])
  const landGeo = useMemo(() => {
    const cells = landCells()
    const pos = new Float32Array(cells.length * 3)
    cells.forEach(([la, lo], i) => { const v = toVec(la, lo, R * 1.001); pos.set([v.x, v.y, v.z], i * 3) })
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.BufferAttribute(pos, 3))
    return g
  }, [])
  const gridGeo = useMemo(() => {
    const pts: number[] = []
    const seg = (a: THREE.Vector3, b: THREE.Vector3) => pts.push(a.x, a.y, a.z, b.x, b.y, b.z)
    for (let lat = -60; lat <= 60; lat += 30) for (let lo = 0; lo < 360; lo += 5) seg(toVec(lat, lo), toVec(lat, lo + 5))
    for (let lo = 0; lo < 360; lo += 30) for (let la = -90; la < 90; la += 5) seg(toVec(la, lo), toVec(la + 5, lo))
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.Float32BufferAttribute(pts, 3))
    return g
  }, [])
  useFrame(({ clock }) => {
    if (!group.current || paused) return
    group.current.rotation.y = -0.62 + Math.sin(clock.elapsedTime * 0.22) * 0.32
  })
  const hq = data.sites.find((s) => s.site.is_hq)
  return (
    <group ref={group} rotation={[0.38, -0.62, 0]}>
      <mesh><sphereGeometry args={[R * 0.992, 64, 48]} /><meshBasicMaterial color={colors.surface} /></mesh>
      <lineSegments geometry={gridGeo}><lineBasicMaterial color={colors.line} transparent opacity={0.7} /></lineSegments>
      <points geometry={landGeo}><pointsMaterial color={colors.muted} size={2.4} sizeAttenuation={false} transparent opacity={0.8} /></points>
      {data.links.map((l, i) => {
        const a = sitePos.get(l.from_site_id)
        const b = sitePos.get(l.to_site_id)
        return a && b ? <Arc key={i} a={a} b={b} color={colors.accent} width={Math.min(1, l.usd_minor / max)} hot={selected === l.to_site_id || selected === l.from_site_id} phase={(i * 0.37) % 1} /> : null
      })}
      {data.sites.map((s) => {
        const p = sitePos.get(s.site.id)!
        const size = 0.02 + 0.045 * Math.sqrt(s.total_usd_minor / max)
        const on = selected === s.site.id
        return (
          <group key={s.site.id} position={p}>
            <mesh onClick={(e) => { e.stopPropagation(); onSelect(on ? null : s.site.id) }} onPointerOver={() => (document.body.style.cursor = 'pointer')} onPointerOut={() => (document.body.style.cursor = '')}>
              {s.site.is_hq ? <boxGeometry args={[size * 1.25, size * 1.25, size * 1.25]} /> : <sphereGeometry args={[size, 20, 14]} />}
              <meshBasicMaterial color={on || s.site.is_hq ? colors.ink : colors.accent} />
            </mesh>
            {on && <mesh><ringGeometry args={[size * 1.6, size * 1.9, 32]} /><meshBasicMaterial color={colors.ink} side={THREE.DoubleSide} /></mesh>}
          </group>
        )
      })}
      {(data.points ?? []).map((pt, i) => {
        const base = pt.site_id ? sitePos.get(pt.site_id) : undefined
        if (!base || !pt.project) return null
        const off = new THREE.Vector3(Math.sin(i * 2.4), Math.cos(i * 1.7), Math.sin(i * 3.1)).multiplyScalar(0.055)
        const pos = base.clone().add(off).normalize().multiplyScalar(R * 1.012)
        return <mesh key={pt.project.id} position={pos} rotation={[i, i * 2, 0]}><octahedronGeometry args={[0.013 + 0.012 * Math.sqrt((pt.project.committed_usd_minor ?? 0) / max)]} /><meshBasicMaterial color={pt.project.kind === 'trip' ? colors.soft : colors.ink} /></mesh>
      })}
      {hq && null}
    </group>
  )
}

export default function SpendMap3D({ data, selected, onSelect }: { data: SpendMap; selected: string | null; onSelect: (id: string | null) => void }) {
  const [paused, setPaused] = useState(false)
  const [ready, setReady] = useState(false)
  useEffect(() => { setReady(true); return () => setReady(false) }, [])
  if (!ready) return null
  return (
    <Canvas dpr={[1, 1.75]} camera={{ position: [0, 0, 3.55], fov: 36 }} gl={{ antialias: true, alpha: true, powerPreference: 'low-power' }} onPointerDown={() => setPaused(true)} aria-hidden>
      <Globe data={data} selected={selected} onSelect={onSelect} paused={paused} />
      <OrbitControls enablePan={false} enableZoom={false} rotateSpeed={0.55} onStart={() => setPaused(true)} />
    </Canvas>
  )
}
