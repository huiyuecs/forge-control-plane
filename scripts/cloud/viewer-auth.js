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
    return {statusCode:401, statusDescription:'Unauthorized',headers:{'www-authenticate':{value:'Basic realm="Private interview demo"'},'cache-control':{value:'no-store'}},body:'Interview access credentials are required.'};
}
