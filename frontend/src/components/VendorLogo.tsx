import { Cpu, CircuitBoard, Monitor } from 'lucide-react'
import { matchArtwork, matchBoardArtwork, matchOSArtwork } from '../lib/vendorArtwork'

export default function VendorLogo({ model, className, boardManufacturer, os }: { model: string; className?: string; boardManufacturer?: string; os?: boolean }) {
  const isBoard = boardManufacturer !== undefined
  const mark = os ? matchOSArtwork(model) : isBoard ? matchBoardArtwork(model, boardManufacturer) : matchArtwork(model)
  const Fallback = os ? Monitor : isBoard ? CircuitBoard : Cpu
  if (!mark) return <Fallback role="img" aria-label={model} className={className} />
  return <img className={className} src={`/vendor/${encodeURIComponent(mark.file)}`} alt={mark.label} title={mark.label} />
}
