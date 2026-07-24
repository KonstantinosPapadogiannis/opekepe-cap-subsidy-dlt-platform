/**
 * Επίσημη σημαία της Ευρωπαϊκής Ένωσης σε ακριβή vector μορφή, σύμφωνα με τις
 * γεωμετρικές προδιαγραφές (αναλογία 3:2, 12 χρυσά πεντάκτινα αστέρια σε κύκλο
 * ακτίνας 1/3 του ύψους, ακτίνα αστεριού 1/18 του ύψους, μία κορυφή προς τα πάνω).
 * Είναι η πραγματική σημαία — απλώς σε διανυσματική (και άρα ακριβή) μορφή.
 * Πανομοιότυπο με το farmer-portal EUFlag (components/web3/EUFlag.tsx).
 */
function starPoints(cx: number, cy: number, outer: number): string {
  const inner = outer * 0.382
  const pts: string[] = []
  for (let i = 0; i < 10; i++) {
    const r = i % 2 === 0 ? outer : inner
    const a = ((-90 + i * 36) * Math.PI) / 180
    pts.push(`${(cx + r * Math.cos(a)).toFixed(2)},${(cy + r * Math.sin(a)).toFixed(2)}`)
  }
  return pts.join(' ')
}

export function EUFlag({ className }: { className?: string }) {
  const W = 216
  const H = 144
  const cx = W / 2
  const cy = H / 2
  const R = H / 3
  const starR = H / 18

  const stars = Array.from({ length: 12 }, (_, k) => {
    const theta = (k * 30 * Math.PI) / 180
    return {
      x: cx + R * Math.sin(theta),
      y: cy - R * Math.cos(theta),
    }
  })

  return (
    <svg
      viewBox={`0 0 ${W} ${H}`}
      className={className}
      role="img"
      aria-label="Σημαία της Ευρωπαϊκής Ένωσης"
      xmlns="http://www.w3.org/2000/svg"
    >
      <rect width={W} height={H} fill="#003399" />
      {stars.map((s, i) => (
        <polygon key={i} points={starPoints(s.x, s.y, starR)} fill="#FFCC00" />
      ))}
    </svg>
  )
}
