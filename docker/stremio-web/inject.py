import pathlib

p = pathlib.Path("/usr/share/nginx/html/index.html")
html = p.read_text(encoding="utf-8")

# Auto-wire Stremio Web to the same origin (reverse-proxied directly to Rivulet Engine)
# so Chrome/Brave/Safari never hit HTTPS->HTTP Mixed Content or CORS blocks.
snippet = (
    "<script>"
    "(function(){"
    "try{"
    "var origin=window.location.origin;"
    "var u=new URL(window.location.href);"
    "if(!u.searchParams.get('streamingServer')||!u.searchParams.get('streamingServerUrl')){"
    "var pRaw=localStorage.getItem('profile');"
    "if(pRaw){"
    "var p=JSON.parse(pRaw);"
    "p.settings=p.settings||{};"
    "if(p.settings.streamingServerUrl!==origin){"
    "p.settings.streamingServerUrl=origin;"
    "localStorage.setItem('profile',JSON.stringify(p));"
    "}"
    "}"
    "u.searchParams.set('streamingServer',origin);"
    "u.searchParams.set('streamingServerUrl',origin);"
    "window.history.replaceState({},'',u.toString());"
    "}"
    "}catch(e){console.warn('auto-server init',e);}"
    "})();"
    "</script>"
)

if "</head>" in html:
    html = html.replace("</head>", snippet + "</head>", 1)
else:
    html = snippet + html

p.write_text(html, encoding="utf-8")
print("Injected auto-server snippet into index.html")
