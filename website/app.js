// Points the main button at the visitor's system, and keeps the links on the newest release
// even when the page was built before it. Without this script every link still works.
(function () {
  var ua = navigator.userAgent, phone = /iPhone|iPad|Android/.test(ua) || (/Mac/.test(ua) && navigator.maxTouchPoints > 1)
  var mine = phone ? '' : /Windows/.test(ua) ? 'windows-amd64' : /Mac/.test(ua) ? 'macos' : ''
  var main = document.getElementById('main-download')
  if (mine) main.textContent = main.dataset[mine === 'macos' ? 'mac' : 'win']
  document.querySelectorAll('.files a').forEach(function (a) {
    var p = a.dataset.platform
    function point() { if (p === mine) main.href = a.href }
    point()
    fetch('https://up.yuzbit.com/v1/yuz-imager/stable?platform=' + p).then(function (r) { return r.json() }).then(function (j) {
      var f = JSON.parse(j.manifest).files[0]
      if (f.platform !== p || f.url.indexOf('https://dl.yuzbit.com/') !== 0) return
      a.href = f.url
      point()
    }).catch(function () {})
  })
})()
