# Vendor artwork

The Overview and Hardware pages use bundled originals from `frontend/public/vendor/`; displaying a device never contacts a remote image host. See `frontend/src/lib/vendorArtwork.ts` for filenames and motherboard source links. Wikimedia filenames match their original filenames. Athlon and the Core i3/i5/i7/i9 badges come from English Wikipedia, the other product artwork from Wikimedia Commons. Check the individual file pages for licensing and redistribution terms; these logos are not covered by the application license.

OS logos use bundled Simple Icons marks for Windows, macOS, Linux, and detected Linux distributions. Unknown distributions use generic Linux. Motherboard logos use the baseboard manufacturer before the display name. MSI, GALAX, Gigabyte and NZXT use supplied files. VenomRX uses the supplied Instagram CDN image, bundled locally because the URL can expire. Arktek serves WebP from its `.png` URL, so the file is stored as `.webp`.

Generic AMD, Arm, Qualcomm and Snapdragon marks come from [Simple Icons 16.40.0](https://www.npmjs.com/package/simple-icons/v/16.40.0). Its [CC0 disclaimer](https://github.com/simple-icons/simple-icons/blob/develop/DISCLAIMER.md) does not grant trademark rights. Marks identify hardware; they do not imply endorsement.

`frontend/src/lib/vendorArtwork.ts` matches collector display names, preferring specific products over brands. The Core i-series artwork identifies the tier, not the CPU generation. An unknown model keeps a generic icon.

Run `node --experimental-strip-types frontend/scripts/vendor-logo-check.mjs` with Node 22 to verify model matching and bundled file formats.
