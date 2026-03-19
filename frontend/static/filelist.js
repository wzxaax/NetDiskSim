let currentSearch = "";  // 搜索信息
let currentCategory = "all";  // 类别信息

let lastFileData = "";  // 用于缓存上次获取的文件数据，避免文件列表未变动时频繁闪烁
let currentPage = 1;  // 初始在第 1 页
const pageSize = 10;  // 每页展示的文件数量

// 搜索处理
function handleSearch() {
    // 获取搜索信息
    const input = document.getElementById("searchInput");
    currentSearch = input.value.trim();

    // 强制刷新并重新加载文件列表
    currentPage = 1;
    lastFileData = "";
    loadFileList();
}

// 分类切换
function setCategory(type) {
    // 切换分类
    currentCategory = type;

    // 更新类型展示的 UI 高亮
    const tabs = document.querySelectorAll(".category-tab");
    tabs.forEach(tab => {
        if (tab.getAttribute("data-type") === type) {
            tab.style.background = "#4caf50";
            tab.style.color = "#fff";
        } else {
            tab.style.background = "#f0f0f0";
            tab.style.color = "#333";
        }
    });

    // 强制刷新并重新加载文件列表
    currentPage = 1;
    lastFileData = "";
    loadFileList();
}

// 切换页码
function changePage(delta) {
    currentPage += delta;
    if (currentPage < 1) currentPage = 1;
    lastFileData = "";
    loadFileList();
}

async function loadFileList() {
    const token = localStorage.getItem('token');

    const fileSection = document.getElementById("fileList");
    const pagination = document.getElementById("pagination");

    try {
        // 发送文件列表请求
        const resp = await fetch(`/file/list?q=${encodeURIComponent(currentSearch)}&type=${currentCategory}&page=${currentPage}&limit=${pageSize}`, {
            headers: { 'Authorization': 'Bearer ' + token }
        });

        if (resp.status === 401) {
            throw new Error("未登录");
        }
        if (!resp.ok) throw new Error("加载文件列表失败");

        const data = await resp.json();
        const files = data.items || [];
        const totalPages = data.total_pages || 0;

        // 如果数据没有变化，直接返回，不刷新分页栏展示
        const dataJson = JSON.stringify(data);
        if (dataJson === lastFileData) {
            return;
        }
        lastFileData = dataJson;

        // 无文件情况
        fileSection.innerHTML = "";
        if (files.length === 0) {
            fileSection.innerHTML = "<li>未找到相关文件</li>";
            pagination.style.display = "none";
            return;
        }

        // 更新分页栏状态
        pagination.style.display = totalPages > 1 ? "block" : "none";
        document.getElementById("pageInfo").textContent = `第 ${currentPage} / ${totalPages} 页`;
        document.getElementById("prevPage").disabled = (currentPage === 1);
        document.getElementById("nextPage").disabled = (currentPage === totalPages || totalPages === 0);

        // 展示各个文件信息
        files.forEach(file => {
            const fileRecord = document.createElement("li");

            let statusText = "";
            let canDownload = true;
            if (file.status === 0) {
                statusText = " (正在合并中...)";
                canDownload = false;
            } else if (file.status === 2) {
                statusText = " (合并失败)";
                canDownload = false;
            }

            const textSpan = document.createElement("span");
            textSpan.textContent = `${file.fileName}  (${formatSize(file.fileSize)})${statusText}`;
            fileRecord.appendChild(textSpan);

            const actionBtns = document.createElement("div");
            actionBtns.className = "action-btns";

            const downloadBtn = document.createElement("button");
            downloadBtn.textContent = "下载";
            downloadBtn.style.backgroundColor = "#2196F3";
            if (!canDownload) {
                downloadBtn.disabled = true;
                downloadBtn.style.backgroundColor = "#ccc";
            } else {
                downloadBtn.onclick = () => downloadFile(file.fileID);
            }
            actionBtns.appendChild(downloadBtn);

            const delBtn = document.createElement("button");
            delBtn.textContent = "删除";
            delBtn.style.backgroundColor = "#ff4d4f";
            delBtn.style.marginLeft = "35px";
            delBtn.onclick = () => confirmDeleteFile(file.fileID, file.fileName);
            actionBtns.appendChild(delBtn);

            fileRecord.appendChild(actionBtns);
            fileSection.appendChild(fileRecord);
        });
    } catch (err) {
        console.error(err);
        if (err.message === "未登录") {
            fileSection.innerHTML = "<li>登录后查看你的文件~~</li>";
        } else {
            fileSection.innerHTML = "<li>加载文件列表失败</li>";
        }
        pagination.style.display = "none";
    }
}

async function downloadFile(fileID) {
    const token = localStorage.getItem('token');

    try {
        // 发送下载请求
        const resp = await fetch(`/file/download/${fileID}`, {
            headers: {
                'Authorization': 'Bearer ' + token
            }
        });

        if (resp.status === 401) {
            throw new Error("未登录");
        }
        if (!resp.ok) {
            const errData = await resp.json();
            if (errData && errData.error) {
                throw new Error(errData.error);
            }
            throw new Error("下载失败");
        }

        // 解析文件名
        // 后端会在响应头的 Content-Disposition 中返回文件名，例如：
        // HTTP/1.1 200 OK
        // Content-Type: application/pdf
        // Content-Disposition: attachment; filename*="report.pdf"
        const disposition = resp.headers.get('Content-Disposition');
        let fileName = 'netdiskFile'; // 默认文件名

        if (disposition) {
            // 定义两个正则表达式来提取文件名
            // filenameStarRegex: 提取 RFC 5987 标准的文件名（支持中文）
            const filenameStarRegex = /filename\*=utf-8''([^;]+)/i;
            // filenameRegex: 提取普通标准的文件名（通常仅支持英文）
            const filenameRegex = /filename=([^;]+)/i;

            // 优先匹配 filename*= 标准，因为它能正确处理中文字符
            let match = disposition.match(filenameStarRegex);
            if (match && match[1]) {
                // 如果匹配成功，需要进行 URL 解码（如 %E5%BC%80%E5%8F%91 转成 "开发"）
                fileName = decodeURIComponent(match[1]);
            } else {
                // 如果没有 filename*=，退而求其次匹配普通的 filename=
                match = disposition.match(filenameRegex);
                if (match && match[1]) {
                    // 去除文件名两边的引号（如果有）
                    fileName = match[1].replace(/["']/g, "");
                }
            }
        }

        // 将返回的文件数据转换为二进制大对象 (Blob)
        const blob = await resp.blob();
        // 触发浏览器下载
        // 在内存中创建一个指向该 Blob 的临时 URL
        const url = window.URL.createObjectURL(blob);
        // 创建一个隐藏的 <a> 标签用于下载
        const a = document.createElement("a");
        a.style.display = 'none';
        a.href = url;
        a.download = fileName; // 设置下载保存时的文件名
        // 将 <a> 标签添加到页面、触发点击
        document.body.appendChild(a);
        a.click();
        // 清理工作
        window.URL.revokeObjectURL(url); // 释放内存中的临时 URL
        document.body.removeChild(a);    // 移除创建的标签
    }
    catch (err) {
        console.error(err);
        if (err.message === "未登录") {
            alert("登录失效，请重新登录");
            window.location.href = '/templates/login.html';
        } else {
            alert("下载出错：" + err.message);
        }
    }
}

async function confirmDeleteFile(fileID, fileName) {
    if (confirm(`确定要删除文件 ${fileName} 吗？此操作不可撤销。`)) {

        const token = localStorage.getItem('token');
        try {
            // 发送删除请求
            const resp = await fetch(`/file/delete/${fileID}`, {
                method: 'DELETE',
                headers: {
                    'Authorization': 'Bearer ' + token
                }
            });

            if (resp.status === 401) {
                throw new Error("未登录");
            }

            if (resp.ok) {
                alert("文件已删除");
                // 强制刷新
                lastFileData = "";
                loadFileList();
            } else {
                const errData = await resp.json();
                if (errData && errData.error) {
                    throw new Error(errData.error);
                }
                throw new Error("删除失败");
            }
        } catch (err) {
            console.error(err);
            if (err.message === "未登录") {
                alert("登录失效，请重新登录");
                window.location.href = '/templates/login.html';
            } else {
                alert("删除出错：" + err.message);
            }
        }
    }
}

// 页面加载后，每秒钟自动刷新一次文件列表
window.onload = () => {
    loadFileList();
    setInterval(loadFileList, 1000);
};
