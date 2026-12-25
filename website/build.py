#!/usr/bin/env python3
"""Builds the Yuz Imager website into dist/. No dependencies.

  python3 build.py              fetch the newest release and system list, then build
  python3 build.py --offline    build from the copies saved in data/
  SITE=https://example.com python3 build.py    the address the site will live at (canonical links, sitemap)
"""
import html, json, os, re, shutil, sys, urllib.request
from datetime import date
from pathlib import Path
from text import HOME, GUIDES, UI

ROOT = Path(__file__).parent
DIST = ROOT / 'dist'
SITE = os.environ.get('SITE', 'https://imager.yuzbit.com').rstrip('/')
API = 'https://up.yuzbit.com/v1/yuz-imager/stable?platform='
PLATFORMS = ['macos', 'windows-amd64', 'windows-arm64']
LANGS = ['en', 'zh']
REPO = 'https://github.com/yuzbit/yuz-imager'
GITHUB = ('<svg aria-hidden="true" viewBox="0 0 16 16" width="20" height="20" fill="currentColor"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></svg>')
HREFLANG = {'en': 'en', 'zh': 'zh-Hans'}
esc = html.escape


def get(url):
    req = urllib.request.Request(url, headers={'User-Agent': 'site-build'})
    with urllib.request.urlopen(req, timeout=20) as r:
        return json.load(r)


def data():
    files, d = {}, ROOT / 'data'
    if '--offline' not in sys.argv:
        rel = {p: json.loads(get(API + p)['manifest']) for p in PLATFORMS}
        cat = get(json.loads(get(API + 'catalog')['manifest'])['files'][0]['url'])
        (d / 'release.json').write_text(json.dumps(rel, indent=1))
        (d / 'systems.json').write_text(json.dumps([s['name'] for s in cat['systems']], indent=1, ensure_ascii=False))
    rel = json.loads((d / 'release.json').read_text())
    for p in PLATFORMS:
        files[p] = {**rel[p]['files'][0], 'version': rel[p]['version'], 'date': rel[p]['publishedAt'][:10]}
        assert files[p]['platform'] == p and files[p]['url'].startswith('https://dl.yuzbit.com/')
    return files, json.loads((d / 'systems.json').read_text())


FILES, SYSTEMS = data()
VERSION = FILES['macos']['version']
COUNT = len(SYSTEMS)


def path(lang, slug=''):
    return ('/' if lang == 'en' else f'/{lang}/') + (f'{slug}/' if slug else '')


def fill(s):
    return s.replace('{n}', str(COUNT)).replace('{v}', VERSION)


def shot(lang, name, alt, sizes, eager=False):
    load = 'fetchpriority="high"' if eager else 'loading="lazy" decoding="async"'
    return (f'<div class="window"><img src="/assets/{lang}-{name}-720.webp" srcset="/assets/{lang}-{name}-720.webp 720w, '
            f'/assets/{lang}-{name}.webp 1440w" sizes="{sizes}" width="1440" height="1040" alt="{esc(alt)}" {load}></div>')


def ld(*nodes):
    s = json.dumps({'@context': 'https://schema.org', '@graph': list(nodes)}, ensure_ascii=False)
    return '<script type="application/ld+json">' + s.replace('</', '<\\/') + '</script>'


def head(lang, slug, title, desc, kind, extra):
    url = SITE + path(lang, slug)
    alts = ''.join(f'<link rel="alternate" hreflang="{HREFLANG[l]}" href="{SITE}{path(l, slug)}">\n' for l in LANGS)
    other = 'zh' if lang == 'en' else 'en'
    loc = {'en': 'en_US', 'zh': 'zh_CN'}
    return f'''<!doctype html>
<html lang="{HREFLANG[lang]}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{esc(title)}</title>
<meta name="description" content="{esc(desc)}">
<link rel="canonical" href="{url}">
{alts}<link rel="alternate" hreflang="x-default" href="{SITE}{path('en', slug)}">
<meta property="og:type" content="{kind}">
<meta property="og:site_name" content="Yuz Imager">
<meta property="og:title" content="{esc(title)}">
<meta property="og:description" content="{esc(desc)}">
<meta property="og:url" content="{url}">
<meta property="og:image" content="{SITE}/assets/og-{lang}.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:locale" content="{loc[lang]}">
<meta property="og:locale:alternate" content="{loc[other]}">
<meta name="twitter:card" content="summary_large_image">
<meta name="theme-color" content="#ffe03a">
<link rel="icon" href="/assets/favicon-48.png" sizes="48x48" type="image/png">
<link rel="icon" href="/assets/icon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/assets/apple-touch-icon.png">
<link rel="stylesheet" href="/style.css">
<script defer src="/_vercel/insights/script.js"></script>
{extra}
</head>
'''


def header(lang, slug):
    other = 'zh' if lang == 'en' else 'en'
    return f'''<header><div class="wrap">
<a class="brand" href="{path(lang)}"><img src="/assets/icon.svg" width="36" height="36" alt="">Yuz Imager</a>
<a class="gh" href="{REPO}">{GITHUB}GitHub</a>
<a href="{path(other, slug)}" lang="{HREFLANG[other]}" hreflang="{HREFLANG[other]}">{UI[lang]['other']}</a>
</div></header>'''


def footer(lang):
    links = ''.join(f'<a href="{path(lang, g)}">{esc(GUIDES[g][lang]["short"])}</a>' for g in GUIDES)
    return f'<footer><div class="wrap"><span>© {date.today().year} Yuz Imager</span>{links}<a href="{REPO}">GitHub</a></div></footer>'


def app_node(lang, desc):
    return {'@type': 'SoftwareApplication', '@id': f'{SITE}/#app', 'name': 'Yuz Imager', 'url': SITE + path(lang),
            'description': desc, 'applicationCategory': 'UtilitiesApplication', 'operatingSystem': 'macOS 12+, Windows 10, Windows 11',
            'softwareVersion': VERSION, 'datePublished': FILES['macos']['date'], 'isAccessibleForFree': True,
            'sameAs': REPO, 'inLanguage': ['en', 'zh-Hans'], 'image': f'{SITE}/assets/og-{lang}.png', 'screenshot': f'{SITE}/assets/{lang}-home.webp',
            'downloadUrl': SITE + path(lang) + '#download', 'offers': {'@type': 'Offer', 'price': '0', 'priceCurrency': 'USD'}}


def plain(s):
    return html.unescape(re.sub('<[^>]+>', '', s))


def home(lang):
    h, u = {k: v for k, v in HOME[lang].items()}, UI[lang]
    desc = fill(h['desc'])
    faq = [(q, fill(a)) for q, a in h['faq']]
    nodes = [app_node(lang, desc),
             {'@type': 'SoftwareSourceCode', 'name': 'Yuz Imager', 'codeRepository': REPO, 'license': 'https://opensource.org/license/mit', 'programmingLanguage': ['Go', 'TypeScript'], 'targetProduct': {'@id': f'{SITE}/#app'}},
             {'@type': 'WebSite', '@id': f'{SITE}/#site', 'name': 'Yuz Imager', 'url': SITE + '/'},
             {'@type': 'FAQPage', 'mainEntity': [{'@type': 'Question', 'name': q, 'acceptedAnswer': {'@type': 'Answer', 'text': plain(a)}} for q, a in faq]}]
    points = ''.join(f'<div><h2>{fill(t)}</h2><p>{p}</p></div>' for t, p in h['points'])
    files = ''.join(f'<a data-platform="{p}" href="{FILES[p]["url"]}">{u["files"][p]}</a>' for p in PLATFORMS)
    preload = (f'<link rel="preload" as="image" href="/assets/{lang}-home-720.webp" imagesrcset="/assets/{lang}-home-720.webp 720w, '
               f'/assets/{lang}-home.webp 1440w" imagesizes="(max-width: 800px) 90vw, 760px">\n')
    return head(lang, '', h['title'], desc, 'website', preload + ld(*nodes)) + f'''<body>
<a class="skip" href="#main">{u['skip']}</a>
<div class="hero">{header(lang, '')}
<div class="wrap in"><h1>{h['h1']}</h1>
<p class="lead">{h['lead']}</p>
<a class="btn" id="main-download" href="#download" data-mac="{u['formac']}" data-win="{u['forwin']}">{u['free']}</a>
<p class="files" id="download">{files}</p></div>
<div class="stage"><div class="wrap">{shot(lang, 'home', h['alt'], '(max-width: 800px) 90vw, 760px', True)}</div></div></div>
<main id="main" class="wrap">
<section class="points">{points}</section>
</main>
<section class="open"><div class="wrap"><h2>{h['open_h']}</h2><p class="lead">{h['open_p']}</p>
<p class="acts"><a class="btn" href="{REPO}">{GITHUB}{h['source']}</a><a href="{REPO}/issues">{h['issue']}</a></p></div></section>
<div class="wrap">
<section class="faq"><h2>{u['faq']}</h2>{''.join(f'<details><summary>{esc(q)}</summary><p>{a}</p></details>' for q, a in faq)}</section>
</div>
{footer(lang)}
<script src="/app.js" defer></script>
</body></html>
'''


def guide(lang, slug):
    g, u = GUIDES[slug][lang], UI[lang]
    url = SITE + path(lang, slug)
    howto = {'@type': 'HowTo', 'name': g['h1'], 'description': g['desc'], 'inLanguage': HREFLANG[lang],
             'tool': [{'@type': 'HowToTool', 'name': 'Yuz Imager'}], 'supply': [{'@type': 'HowToSupply', 'name': g['supply']}],
             'step': [{'@type': 'HowToStep', 'position': i + 1, 'name': plain(t), 'text': plain(p)} for i, (t, p) in enumerate(g['steps'])]}
    crumbs = {'@type': 'BreadcrumbList', 'itemListElement': [
        {'@type': 'ListItem', 'position': 1, 'name': 'Yuz Imager', 'item': SITE + path(lang)},
        {'@type': 'ListItem', 'position': 2, 'name': g['h1'], 'item': url}]}
    steps = ''.join(f'<li><strong>{t}</strong><br>{p}</li>' for t, p in g['steps'])
    also = ''.join(f'<li><a href="{path(lang, k)}">{GUIDES[k][lang]["h1"]}</a></li>' for k in GUIDES if k != slug)
    return head(lang, slug, g['title'], g['desc'], 'article', ld(howto, crumbs)) + f'''<body class="guide">
<a class="skip" href="#main">{u['skip']}</a>
{header(lang, slug)}
<main id="main"><h1>{g['h1']}</h1>
<p class="lead">{fill(g['lead'])}</p>
<a class="btn" href="{path(lang)}#download">{u['free']}</a>
{shot(lang, g['img'], g['alt'], '(max-width: 800px) 90vw, 712px')}
<h2>{g['need_h']}</h2><ul>{''.join(f'<li>{x}</li>' for x in g['need'])}</ul>
<h2>{g['steps_h']}</h2><ol>{steps}</ol>
{g['rest']}
<h2>{u['also']}</h2><ul>{also}</ul>
</main>
{footer(lang)}
</body></html>
'''


shutil.rmtree(DIST, ignore_errors=True)
shutil.copytree(ROOT / 'assets', DIST / 'assets')
shutil.copytree(ROOT / 'static', DIST, dirs_exist_ok=True) # served as they are, such as search engines' verification files
for f in ('style.css', 'app.js'):
    shutil.copy(ROOT / f, DIST / f)
urls = ''
for slug in ['', *GUIDES]:
    for lang in LANGS:
        out = DIST / path(lang, slug).lstrip('/') / 'index.html'
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(guide(lang, slug) if slug else home(lang))
        alts = ''.join(f'<xhtml:link rel="alternate" hreflang="{HREFLANG[l]}" href="{SITE}{path(l, slug)}"/>' for l in LANGS)
        urls += f'<url><loc>{SITE}{path(lang, slug)}</loc><lastmod>{date.today()}</lastmod>{alts}</url>\n'
(DIST / 'sitemap.xml').write_text('<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n' + urls + '</urlset>\n')
(DIST / 'robots.txt').write_text(f'User-agent: *\nAllow: /\n\nSitemap: {SITE}/sitemap.xml\n')
(DIST / '404.html').write_text(f'''<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex"><title>Page not found | Yuz Imager</title><link rel="stylesheet" href="/style.css"></head>
<body class="guide">{header('en', '')}<main><h1>Page not found</h1><p>This page doesn't exist. <a href="/">Go to Yuz Imager</a></p><p lang="zh-Hans">没有这个页面。<a href="/zh/">前往 Yuz Imager 首页</a></p></main></body></html>''')
print(f'dist/ built for {SITE}: version {VERSION}, {COUNT} systems')
