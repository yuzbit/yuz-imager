# Yuz Imager website

Static site, English at `/` and Chinese at `/zh/`, with a Windows and a Linux USB guide in each. Python 3 only, no packages.

    python3 build.py                              # fetch the newest release and system list, build dist/
    python3 build.py --offline                    # use the copies in data/
    SITE=https://example.com python3 build.py     # set the final address (canonical links, sitemap, share images)

- Words: `text.py`. Layout: `build.py`, `style.css`. Upload `dist/` to any static host.
- `app.js` updates the download links from up.yuzbit.com, so a new app release doesn't need a new build.
  Rebuild when the system list changes.
- `assets/og-*.png` are screenshots of `og.html` (`#en`, `#zh`) at 1200 x 630.

## Hosting

Vercel project with this repository, Root Directory `website`; `vercel.json` holds the rest. A push to `main` that changes
this folder publishes it. Domain `imager.yuzbit.com`: a CNAME in Cloudflare DNS to the target Vercel shows, proxy off.

Vercel Web Analytics counts visits, without cookies. Its script exists only on Vercel, so a local preview reports it missing.
