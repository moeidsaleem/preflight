import { Html, OrbitControls } from '@react-three/drei'
import { Canvas, useFrame } from '@react-three/fiber'
import { useMemo, useRef, useState } from 'react'
import * as THREE from 'three'
import type { SpendMap } from '@/api/types'
import { useTheme } from '@/lib/theme'
import { formatUsd } from '@/lib/money'

const R = 1
const toVec = (lat: number, lon: number, r = R) => {
  const la = (lat * Math.PI) / 180
  const lo = (lon * Math.PI) / 180
  return new THREE.Vector3(r * Math.cos(la) * Math.sin(lo), r * Math.sin(la), r * Math.cos(la) * Math.cos(lo))
}

function cssColor(name: string, fallback: string) {
  const v = getComputedStyle(document.documentElement).getPropertyValue(name).trim()
  return v || fallback
}

function Arc({ a, b, color, width }: { a: THREE.Vector3; b: THREE.Vector3; color: string; width: number }) {
  const curve = useMemo(() => {
    const mid = a.clone().add(b).multiplyScalar(0.5)
    const lift = 1 + a.distanceTo(b) * 0.45
    mid.normalize().multiplyScalar(lift)
    return new THREE.QuadraticBezierCurve3(a, mid, b)
  }, [a, b])
  const geo = useMemo(() => new THREE.TubeGeometry(curve, 40, 0.004 + width * 0.004, 6, false), [curve, width])
  return <mesh geometry={geo}><meshBasicMaterial color={color} transparent opacity={0.75} /></mesh>
}

function Globe({ data, selected, onSelect, paused }: { data: SpendMap; selected: string | null; onSelect: (id: string | null) => void; paused: boolean }) {
  const group = useRef<THREE.Group>(null)
  const { theme } = useTheme()
  const colors = useMemo(() => ({ line: cssColor('--line-strong', '#b1a9a0'), accent: cssColor('--accent', '#2d5167'), ink: cssColor('--text-1', '#2c2d32'), soft: cssColor('--accent-soft', '#b2c6d5'), surface: cssColor('--surface', '#ffffff') }), [theme]) // eslint-disable-line react-hooks/exhaustive-deps
  useFrame((_, dt) => { if (group.current && !paused) group.current.rotation.y += dt * 0.08 })
  const max = Math.max(1, ...data.sites.map((s) => s.total_usd_minor))
  const hq = data.sites.find((s) => s.site.is_hq)
  const sitePos = useMemo(() => new Map(data.sites.map((s) => [s.site.id, toVec(s.site.lat, s.site.lon)])), [data])
  const gridLines = useMemo(() => {
    const out: THREE.Vector3[][] = []
    for (let lat = -60; lat <= 60; lat += 30) out.push(Array.from({ length: 73 }, (_, i) => toVec(lat, i * 5)))
    for (let lon = 0; lon < 360; lon += 30) out.push(Array.from({ length: 37 }, (_, i) => toVec(-90 + i * 5, lon)))
    return out
  }, [])
  return (
    <group ref={group} rotation={[0.25, -0.5, 0]}>
      <mesh><sphereGeometry args={[R * 0.995, 48, 32]} /><meshBasicMaterial color={colors.surface} transparent opacity={0.9} /></mesh>
      {gridLines.map((pts, i) => (
        <line key={i}>
          <bufferGeometry attach="geometry" setFromPoints={pts as never} />
          <lineBasicMaterial attach="material" color={colors.line} transparent opacity={0.45} />
        </line>
      ))}
      {data.links.map((l, i) => {
        const a = sitePos.get(l.from_site_id)
        const b = sitePos.get(l.to_site_id)
        return a && b ? <Arc key={i} a={a} b={b} color={colors.accent} width={Math.min(1, l.usd_minor / max)} /> : null
      })}
      {data.sites.map((s) => {
        const p = sitePos.get(s.site.id)!
        const size = 0.022 + 0.05 * Math.sqrt(s.total_usd_minor / max)
        const on = selected === s.site.id
        return (
          <group key={s.site.id} position={p}>
            <mesh onClick={(e) => { e.stopPropagation(); onSelect(on ? null : s.site.id) }} onPointerOver={() => (document.body.style.cursor = 'pointer')} onPointerOut={() => (document.body.style.cursor = '')}>
              {s.site.is_hq ? <boxGeometry args={[size * 1.8, size * 1.8, size * 1.8]} /> : <sphereGeometry args={[size, 16, 12]} />}
              <meshBasicMaterial color={on ? colors.ink : s.site.is_hq ? colors.ink : colors.accent} />
            </mesh>
            {(on || s.site.is_hq) && (
              <Html distanceFactor={4} center zIndexRange={[10, 0]} style={{ pointerEvents: 'none' }} position={[0, 0.09, 0]}>
                <span className="whitespace-nowrap rounded-[3px] border border-line-strong bg-surface px-1.5 py-0.5 text-[11px] text-ink">{s.site.name}{on ? `, USD ${formatUsd(s.total_usd_minor, { compact: true })}` : ''}</span>
              </Html>
            )}
          </group>
        )
      })}
      {(data.points ?? []).map((pt, i) => {
        const base = pt.site_id ? sitePos.get(pt.site_id) : undefined
        if (!base || !pt.project) return null
        const off = new THREE.Vector3(Math.sin(i * 2.4), Math.cos(i * 1.7), Math.sin(i * 3.1)).multiplyScalar(0.05)
        const pos = base.clone().add(off).normalize().multiplyScalar(R * 1.01)
        return <mesh key={pt.project.id} position={pos} rotation={[i, i * 2, 0]}><octahedronGeometry args={[0.014 + 0.012 * Math.sqrt((pt.project.committed_usd_minor ?? 0) / max)]} /><meshBasicMaterial color={pt.project.kind === 'trip' ? colors.soft : colors.ink} /></mesh>
      })}
      {hq && null}
    </group>
  )
}

export default function SpendMap3D({ data, selected, onSelect }: { data: SpendMap; selected: string | null; onSelect: (id: string | null) => void }) {
  const [paused, setPaused] = useState(false)
  return (
    <Canvas dpr={[1, 1.75]} camera={{ position: [0, 0, 3.1], fov: 38 }} gl={{ antialias: true, alpha: true, powerPreference: 'low-power' }} onPointerDown={() => setPaused(true)} aria-hidden>
      <Globe data={data} selected={selected} onSelect={onSelect} paused={paused} />
      <OrbitControls enablePan={false} enableZoom={false} rotateSpeed={0.6} onStart={() => setPaused(true)} />
    </Canvas>
  )
}
