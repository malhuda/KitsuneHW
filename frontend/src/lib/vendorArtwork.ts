type Mark = { file: string; label: string; pattern: RegExp }
type BoardMark = Mark & { source?: string }

const commons = 'https://commons.wikimedia.org/wiki/File:'
export const boardArtwork: BoardMark[] = [
  { file: 'MSI-logo-horiz-cmyk-blk-for-screen.png', label: 'MSI', pattern: /\bmsi\b|\bmicro[ -]*star\b/i },
  { file: 'Super_Micro_Computer_Logo.svg', label: 'Supermicro', pattern: /\bsuper[ -]*micro\b/i, source: `${commons}Super_Micro_Computer_Logo.svg` },
  { file: 'Lenovo_(2015).svg', label: 'Lenovo', pattern: /\blenovo\b/i, source: `${commons}Lenovo_(2015).svg` },
  { file: 'ASRock_Logo.svg', label: 'ASRock', pattern: /\basrock(?:rack)?\b/i, source: `${commons}ASRock_Logo.svg` },
  { file: 'ASUS_Logo.svg', label: 'ASUS', pattern: /\basus(?:tek)?\b/i, source: `${commons}ASUS_Logo.svg` },
  { file: 'arktek.webp', label: 'Arktek', pattern: /\barktek\b/i, source: 'https://www.arktekco.com/wp-content/uploads/2021/02/logo-1-1.png' },
  { file: 'biostar.svg', label: 'BIOSTAR', pattern: /\bbiostar\b/i, source: 'https://i.logos-download.com/1398/323-f38de6ce28f55503cbf52962279fd981.svg/Biostar_Logo_1986.svg?dl' },
  { file: 'digital-alliance.png', label: 'Digital Alliance', pattern: /\bdigital[ -]*alliance\b/i, source: 'https://digitalalliance.co.id/wp-content/uploads/2021/02/logo-da.png' },
  { file: 'ECS_Elitegroup_logo.svg', label: 'ECS', pattern: /\becs\b|\belite[ -]*group\b/i, source: `${commons}ECS_Elitegroup_logo.svg` },
  { file: 'Galax.svg', label: 'GALAX', pattern: /\bgalax\b/i },
  { file: 'gigabyte-com-brandmark.svg', label: 'Gigabyte', pattern: /\bgiga[ -]*byte\b/i },
  { file: 'maxsun.png', label: 'MAXSUN', pattern: /\bmaxsun\b/i, source: 'https://www.maxsun.com/cdn/shop/files/maxsun_23d9adff-e4b4-4645-8bc0-dc04f6895aa5.png' },
  { file: 'nzxt-com-logo.png', label: 'NZXT', pattern: /\bnzxt\b/i },
  { file: 'venomrx.jpg', label: 'VenomRX', pattern: /\bvenom[ -]*rx\b/i },
]

export function matchBoardArtwork(model: string, manufacturer?: string) {
  return boardArtwork.find(mark => mark.pattern.test(manufacturer ?? ''))
    ?? boardArtwork.find(mark => mark.pattern.test(model))
}

// Match product families before their parent brands. CPU names can include an integrated GPU.
export const artwork: Mark[] = [
  { file: 'AMD_Threadripper_wordmark.svg', label: 'AMD Threadripper', pattern: /\bthreadripper\b/i },
  { file: 'AMD_Ryzen_logo.svg', label: 'AMD Ryzen', pattern: /\bryzen\b/i },
  { file: 'AMD_Epyc_wordmark.svg', label: 'AMD EPYC', pattern: /\bepyc\b/i },
  { file: 'Athlon_logo.png', label: 'AMD Athlon', pattern: /\bathlon\b/i },
  { file: 'AMD_Radeon_RX_Vega_Series_logo.png', label: 'AMD Radeon RX Vega', pattern: /\bradeon\s+rx\s+vega\b/i },
  { file: 'AMD_Radeon_logo_2019.png', label: 'AMD Radeon', pattern: /\bradeon\b/i },
  { file: 'NVIDIA_logo.svg', label: 'NVIDIA', pattern: /\bnvidia\b|geforce|quadro|tesla/i },
  ...[5, 7, 9].map(n => ({ file: `Intel-Core-Ultra-${n}-Badge-2023.png`, label: `Intel Core Ultra ${n}`, pattern: new RegExp(`\\bcore\\s+ultra\\s+${n}\\b`, 'i') })),
  ...[3, 5, 7, 9].map(n => ({ file: `Intel_Core_i${n}_(11th_generation,_logo).svg`, label: `Intel Core i${n}`, pattern: new RegExp(`\\bcore\\s+i${n}\\b`, 'i') })),
  ...[3, 5, 7].map(n => ({ file: `Intel-Core-${n}-Badge-2023.png`, label: `Intel Core ${n}`, pattern: new RegExp(`\\bcore\\s+${n}\\b`, 'i') })),
  { file: 'Intel_Core_2023_logo.png', label: 'Intel Core', pattern: /\bintel\s+core\b|\bcore\s+(?:ultra|duo|solo)\b/i },
  { file: 'Intel_Atom_2020_logo.svg', label: 'Intel Atom', pattern: /\b(?:intel\s+)?atom\b/i },
  { file: 'Intel_Celeron_2020_logo.svg', label: 'Intel Celeron', pattern: /\bceleron\b/i },
  { file: 'Intel_Pentium_2020_logo.svg', label: 'Intel Pentium', pattern: /\bpentium\b/i },
  { file: 'Intel-Xeon-Badge-2024.jpg', label: 'Intel Xeon', pattern: /\bxeon\b/i },
  { file: 'Intel_logo_2023.svg', label: 'Intel', pattern: /\bintel\b/i },
  { file: 'amd.svg', label: 'AMD', pattern: /\bamd\b|phenom/i },
  { file: 'snapdragon.svg', label: 'Snapdragon', pattern: /snapdragon/i },
  { file: 'qualcomm.svg', label: 'Qualcomm', pattern: /qualcomm/i },
  { file: 'arm.svg', label: 'Arm', pattern: /\barm\b|cortex|neoverse/i },
]

export const osArtwork: Mark[] = [
  { file: 'windows.svg', label: 'Windows', pattern: /windows|win32|win64/i },
  { file: 'os-ubuntu.svg', label: 'Ubuntu', pattern: /ubuntu/i },
  { file: 'os-debian.svg', label: 'Debian', pattern: /debian/i },
  { file: 'os-fedora.svg', label: 'Fedora', pattern: /fedora/i },
  { file: 'os-manjaro.svg', label: 'Manjaro', pattern: /manjaro/i },
  { file: 'os-endeavouros.svg', label: 'EndeavourOS', pattern: /endeavour\s*os/i },
  { file: 'os-cachyos.svg', label: 'CachyOS', pattern: /cachy\s*os/i },
  { file: 'os-archlinux.svg', label: 'Arch Linux', pattern: /arch\s*linux/i },
  { file: 'os-linuxmint.svg', label: 'Linux Mint', pattern: /linux\s*mint/i },
  { file: 'os-opensuse.svg', label: 'openSUSE', pattern: /opensuse|open\s*suse|suse/i },
  { file: 'os-centos.svg', label: 'CentOS', pattern: /centos/i },
  { file: 'os-almalinux.svg', label: 'AlmaLinux', pattern: /alma\s*linux/i },
  { file: 'os-rockylinux.svg', label: 'Rocky Linux', pattern: /rocky\s*linux/i },
  { file: 'os-kalilinux.svg', label: 'Kali Linux', pattern: /kali\s*linux/i },
  { file: 'os-redhat.svg', label: 'Red Hat', pattern: /red\s*hat|rhel/i },
  { file: 'os-alpinelinux.svg', label: 'Alpine Linux', pattern: /alpine/i },
  { file: 'os-nixos.svg', label: 'NixOS', pattern: /nixos/i },
  { file: 'os-deepin.svg', label: 'Deepin', pattern: /deepin/i },
  { file: 'os-voidlinux.svg', label: 'Void Linux', pattern: /void\s*linux/i },
  { file: 'os-popos.svg', label: 'Pop!_OS', pattern: /pop!?[_ ]?os/i },
  { file: 'os-elementary.svg', label: 'elementary OS', pattern: /elementary/i },
  { file: 'os-gentoo.svg', label: 'Gentoo', pattern: /gentoo/i },
  { file: 'os-slackware.svg', label: 'Slackware', pattern: /slackware/i },
  { file: 'os-zorin.svg', label: 'Zorin OS', pattern: /zorin/i },
  { file: 'os-mxlinux.svg', label: 'MX Linux', pattern: /mx\s*linux/i },
  { file: 'os-solus.svg', label: 'Solus', pattern: /solus/i },
  { file: 'os-raspberrypi.svg', label: 'Raspberry Pi OS', pattern: /raspberry\s*pi/i },
  { file: 'os-kde.svg', label: 'KDE neon', pattern: /kde\s*neon/i },
  { file: 'os-apple.svg', label: 'Apple', pattern: /macos|mac\s*os|darwin|apple/i },
  { file: 'os-linux.svg', label: 'Linux', pattern: /linux|garuda/i },
]

export function matchOSArtwork(model: string) {
  return osArtwork.find(mark => mark.pattern.test(model))
}

export function matchArtwork(model: string) {
  const name = model.replace(/\((?:tm|r)\)|[®™]/gi, ' ').replace(/\s+/g, ' ')
  return artwork.find(mark => mark.pattern.test(name))
}
