const uploadStates = new Map();  // 用于存储每个任务的上传状态 { percent, isPaused, isCancelled }，以任务唯一标识 taskId 为键

let activeUploadCount = 0;

// 监听窗口关闭/刷新事件，提示用户存在未完成的上传任务
window.addEventListener('beforeunload', (e) => {
    if (activeUploadCount > 0) {
        // 标准做法：阻止默认行为并设置返回值（现代浏览器会弹出默认警告框）
        e.preventDefault();
        e.returnValue = ''; // 现代浏览器不再支持自定义提示语，但必须设置此值才会触发弹窗
    }
});


/* 更新或创建指定任务的进度条 */
function updateProgress(taskId, percent, statusText, fileName, fileMD5) {
    const queueList = document.getElementById("uploadQueueList");
    // 定位上传列表中 taskId 对应的条目
    let item = document.getElementById(`task-${taskId}`);

    // 如果条目不存在，则创建一个新的任务行
    if (!item) {
        item = document.createElement("div");
        item.id = `task-${taskId}`;
        item.className = "upload-item";
        item.style.marginBottom = "15px";
        item.style.padding = "10px";
        item.style.border = "1px solid #eee";
        item.style.borderRadius = "8px";
        item.innerHTML = `
            <div style="font-size: 14px; font-weight: bold; margin-bottom: 5px;">${fileName}</div>
            <div style="background: #eee; border-radius: 10px; height: 10px; width: 100%; position: relative; overflow: hidden;">
                <div class="progress-bar-fill" style="background: #4caf50; height: 100%; width: 0%; transition: width 0.2s;"></div>
            </div>
            <div style="display: flex; justify-content: space-between; align-items: center; margin-top: 5px;">
                <div class="status-msg" style="font-size: 12px; color: #666;">准备中...</div>
                <div class="controls">
                    <button class="pause-btn" style="font-size: 12px; padding: 2px 8px; cursor: pointer;">暂停</button>
                    <button class="cancel-btn" style="font-size: 12px; padding: 2px 8px; cursor: pointer; background: #ff4d4f; color: white; border: none; border-radius: 4px; margin-left: 5px;">取消</button>
                </div>
            </div>
        `;
        queueList.appendChild(item);

        // 对暂停按钮、取消按钮绑定事件
        const pauseBtn = item.querySelector(".pause-btn");
        const cancelBtn = item.querySelector(".cancel-btn");

        pauseBtn.onclick = () => {
            const state = uploadStates.get(taskId);
            if (!state) return;
            if (state.isPaused) {
                state.isPaused = false;
                pauseBtn.textContent = "暂停";
            } else {
                state.isPaused = true;
                pauseBtn.textContent = "继续";
                status.textContent = `已暂停 (${state.percent}%)`;
            }
        };

        cancelBtn.onclick = async () => {
            if (confirm(`确定要取消 ${fileName} 的上传吗？已上传的部分将被清理`)) {
                const state = uploadStates.get(taskId);
                if (state) state.isCancelled = true;
                if (fileMD5) {
                    await cancelUploadOnServer(fileMD5);
                }
                item.remove();
            }
        };
    }

    // 更新进度条显示
    const bar = item.querySelector(".progress-bar-fill");
    bar.style.width = percent + "%";

    // 更新任务的百分比信息
    const state = uploadStates.get(taskId);
    if (state) state.percent = percent;

    // 显示状态以及百分比
    const status = item.querySelector(".status-msg");
    if (statusText) {
        status.textContent = `${statusText} (${percent}%)`;
    } else {
        status.textContent = `${percent}%`;
    }
}

/* 启动批量上传   fileList 为选中的文件列表 */
async function startUpload(fileList) {
    // 未选择任何文件的情况处理
    if (!fileList || fileList.length === 0) {
        alert("请先选择文件");
        return;
    }

    // 将 fileList 转换为数组
    const tasks = Array.from(fileList).map((file, index) => {
        // 生成一个临时的任务 ID
        const taskId = `task-${Date.now()}-${index}`;
        return processSingleFile(file, taskId);
    });
    // 并发执行所有上传任务
    await Promise.all(tasks);
    // 全部文件的上传逻辑完成后刷新列表
    await loadFileList();
}

/* 单个文件的上传流程 */
async function processSingleFile(file, taskId) {
    activeUploadCount++;  // 上传任务开始
    // 初始化 < MD5 计算阶段 > 的进度条
    updateProgress(taskId, 0, "正在识别文件...", file.name);

    try {
        // 先计算文件的 MD5
        const fileMD5 = await calculateFileMD5(file, taskId);

        // 准备上传，初始化上传任务状态信息
        uploadStates.set(taskId, { percent: 0, isPaused: false, isCancelled: false });

        // 发送上传请求
        const token = localStorage.getItem('token');
        const userName = localStorage.getItem('userName');

        const initResp = await fetch('/file/upload/init', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'Authorization': 'Bearer ' + token
            },
            body: JSON.stringify({
                fileMD5: fileMD5,
                fileName: file.name,
                userName: userName
            })
        });

        if (initResp.status === 401) {
            updateProgress(taskId, 0, "登录失效，请重新登录后再上传");
            return;
        }

        if (!initResp.ok) {
            const errData = await initResp.json();
            updateProgress(taskId, 0, "上传失败：" + errData.error);
            return;
        }

        const initResult = await initResp.json();

        if (initResult.exists) {
            // !! 秒传场景
            updateProgress(taskId, 100, "上传成功！正在同步你的文件...", file.name);
        } else {
            // !! 普通上传场景
            // 文件分片
            const uploadedChunks = initResult.uploaded || [];
            const chunkSize = 4 * 1024 * 1024;
            const totalChunks = Math.ceil(file.size / chunkSize);

            // 依次上传数据块
            for (let i = 0; i < totalChunks; i++) {
                // 若任务取消，直接结束操作
                if (uploadStates.get(taskId).isCancelled) return;

                // 若任务暂停，轮询等待（同时也会检测任务是否被取消）
                while (uploadStates.get(taskId).isPaused) {
                    if (uploadStates.get(taskId).isCancelled) return;
                    await new Promise(r => setTimeout(r, 500));
                }

                // 确定当前上传分片，更新进度展示
                const chunkIdx = i + 1;
                const progress = Math.floor((i / totalChunks) * 100);
                updateProgress(taskId, progress, `上传分块 ${chunkIdx}/${totalChunks}...`, file.name, fileMD5);

                // 如果该分片已上传，则跳过
                if (uploadedChunks.includes(chunkIdx)) continue;

                // 计算当前分片在文件中的起始位置和结束位置，并获取当前分片
                const start = i * chunkSize;
                const end = Math.min(file.size, start + chunkSize);
                const chunk = file.slice(start, end);

                // 等待当前分片上传完成
                await uploadPart(fileMD5, chunkIdx, chunk, taskId);
            }

            // 发送合并分片请求
            if (uploadStates.get(taskId).isCancelled) return;

            updateProgress(taskId, 99, "请求合并中...", file.name);

            const mergeResp = await fetch('/file/upload/merge', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                    'Authorization': 'Bearer ' + token
                },
                body: JSON.stringify({
                    fileMD5: fileMD5,
                    fileName: file.name,
                    fileSize: file.size,
                    totalSlices: totalChunks,
                    userName: userName
                })
            });

            if (mergeResp.status === 200) {
                updateProgress(taskId, 100, "上传成功！正在同步你的文件...", file.name);
            } else {
                updateProgress(taskId, 0, "文件同步失败", file.name);
            }
        }
    } catch (err) {
        console.error("上传异常:", err);
        updateProgress(taskId, 0, `上传过程中出现错误，建议尝试重新登录后继续上传`, file.name);
    } finally {
        activeUploadCount--;  // 无论任务是否成功，任务均结束
        uploadStates.delete(taskId);  // 移除任务状态信息
    }

    // 完成后保留 5 秒再移除进度条
    setTimeout(() => {
        const item = document.getElementById(`task-${taskId}`);
        if (item) item.remove();
    }, 5000);
}

async function calculateFileMD5(file, taskId) {
    return new Promise((resolve, reject) => {
        const chunkSize = 4 * 1024 * 1024;
        const chunks = Math.ceil(file.size / chunkSize);
        let currentChunk = 0;
        const spark = new SparkMD5.ArrayBuffer();
        const fileReader = new FileReader();

        fileReader.onload = e => {
            spark.append(e.target.result);
            currentChunk++;
            const percent = Math.floor((currentChunk / chunks) * 100);
            updateProgress(taskId, percent, "正在识别文件...", file.name);

            if (currentChunk < chunks) {
                loadNext();
            } else {
                resolve(spark.end());
            }
        };

        fileReader.onerror = () => reject(new Error("读取文件失败"));

        function loadNext() {
            const start = currentChunk * chunkSize;
            const end = Math.min(start + chunkSize, file.size);
            fileReader.readAsArrayBuffer(file.slice(start, end));
        }

        loadNext();
    });
}

/* 文件分片的上传 */
async function uploadPart(fileMD5, idx, chunk, taskId) {
    const token = localStorage.getItem('token');
    const formData = new FormData();
    formData.append("fileMD5", fileMD5);
    formData.append("idx", idx);
    formData.append("file", chunk);

    const resp = await fetch('/file/upload/part', {
        method: 'POST',
        headers: { 'Authorization': 'Bearer ' + token },
        body: formData
    });

    if (resp.status !== 200) throw new Error(`分片 ${idx} 上传失败`);
}

/* 取消文件上传 */
async function cancelUploadOnServer(fileMD5) {
    const token = localStorage.getItem('token');
    try {
        await fetch('/file/upload/cancel', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'Authorization': 'Bearer ' + token
            },
            body: JSON.stringify({ fileMD5 })
        });
    } catch (err) {
        console.error("取消上传失败:", err);
    }
}
