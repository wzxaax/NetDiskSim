/**
 * 通用请求工具，自动处理身份验证和错误展示
 */
async function request(url, options = {}) {
    const token = localStorage.getItem('token');

    // 默认请求头
    const defaultHeaders = {
        'Authorization': token ? 'Bearer ' + token : ''
    };

    // 如果是 JSON 请求，自动添加 Content-Type
    if (options.body && typeof options.body === 'object' && !(options.body instanceof FormData)) {
        defaultHeaders['Content-Type'] = 'application/json';
        options.body = JSON.stringify(options.body);
    }

    options.headers = { ...defaultHeaders, ...options.headers };

    try {
        const response = await fetch(url, options);

        // 处理 401 身份未验证
        if (response.status === 401) {
            const data = await response.json().catch(() => ({}));
            // 如果是在登录页面尝试登录失败，不应该跳转
            if (window.location.pathname.includes('login.html')) {
                const errorMsg = data.error || "登录失败";
                alert(errorMsg);
                throw new Error(errorMsg);
            }
            alert("登录失效或未登录，请重新登录");
            localStorage.removeItem('token');
            localStorage.removeItem('userName');
            window.location.href = '/templates/login.html';
            return null;
        }

        const data = await response.json();

        // 处理业务逻辑错误 (假设后端返回 { error: "..." })
        if (!response.ok) {
            const errorMsg = data.error || "请求失败";
            alert(errorMsg);
            throw new Error(errorMsg);
        }

        return data;
    } catch (err) {
        console.error("请求出错:", err);
        // 如果不是 401 (已经跳转)，且不是已经 alert 过的业务错误，则再次提示
        if (!err.message.includes("请求失败") && !err.message.includes(window.location.href)) {
            // 避免重复弹窗
        }
        throw err;
    }
}

/**
 * 格式化文件大小
 */
function formatSize(bytes) {
    if (bytes === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i];
}
