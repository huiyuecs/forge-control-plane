// Render placeholders only into ignored deployment state, never into Git.
function handler(event) {
    var request = event.request;
    var headers = request.headers;
    var method = request.method;
    var host = headers.host.value;
    if (method !== 'GET' && method !== 'HEAD' && method !== 'OPTIONS' && headers.origin && headers.origin.value !== 'https://' + host) {
        return {statusCode:403, statusDescription:'Forbidden', body:'Cross-site mutations are not allowed.'};
    }
    var cookie = request.cookies.forge_demo_session;
    if (cookie && cookie.value === '__SESSION__') return request;
    if (headers.authorization && headers.authorization.value === '__BASIC__') {
        var query = [];
        for (var key in request.querystring) {
            var item = request.querystring[key];
            var values = item.multiValue || [item];
            for (var i=0;i<values.length;i++) query.push(encodeURIComponent(key)+'='+encodeURIComponent(values[i].value));
        }
        return {statusCode:302, statusDescription:'Found', headers:{location:{value:request.uri+(query.length?'?'+query.join('&'):'')},'cache-control':{value:'no-store'}},cookies:{forge_demo_session:{value:'__SESSION__',attributes:'Secure; HttpOnly; SameSite=Strict; Path=/; Max-Age=172800'}}};
    }
    var page = '<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Interview demo access</title><style>body{font:16px system-ui;background:#101914;color:#e6f1e7;max-width:420px;margin:12vh auto;padding:24px}label,input,button{display:block;width:100%;box-sizing:border-box}label{margin:20px 0}input,button{font:inherit;padding:12px;margin-top:8px;border-radius:8px;border:1px solid #68836b}button{background:#b9ee8b;cursor:pointer}p{line-height:1.6;color:#b8cbb9}</style><h1>Interview demo access</h1><p>This private cloud workspace is available for a limited demonstration.</p><form id="login"><label>Username<input id="user" autocomplete="username" required></label><label>Password<input id="pass" type="password" autocomplete="current-password" required></label><button>Open workspace</button><p id="error" role="alert"></p></form><script>document.getElementById("login").onsubmit=async function(e){e.preventDefault();var message=document.getElementById("error");message.textContent="Connecting...";try{var r=await fetch(location.pathname+location.search,{headers:{Authorization:"Basic "+btoa(document.getElementById("user").value+":"+document.getElementById("pass").value)},credentials:"same-origin"});if(r.ok){location.reload()}else{message.textContent="Access denied. Check your credentials."}}catch(e){message.textContent="Unable to connect. Please try again."}}</script></html>';
    return {statusCode:401, statusDescription:'Unauthorized',headers:{'content-type':{value:'text/html; charset=utf-8'},'cache-control':{value:'no-store'},'content-security-policy':{value:"default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'"}},body:page};
}
