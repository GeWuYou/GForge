// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

#if UNITY_EDITOR
using System;
using System.IO;
using System.Net;
using System.Text;
using System.Threading;
using UnityEditor;
using UnityEngine;

namespace GForge.Editor
{
    /// <summary>
    /// Automatically applies GForge sidecar metadata (*.sheet.json hitboxes/hurtboxes/colliders
    /// and atlas slicing, *.ruletile.json, *.asset.json) when importing exported assets.
    /// </summary>
    public sealed class GForgeAssetPostprocessor : AssetPostprocessor
    {
        [Serializable]
        private sealed class SheetMetaSidecar
        {
            public int cols;
            public int rows;
            public int cell_width;
            public int cell_height;
            public float anchor_x_ratio;
            public float bottom_pad_ratio;
            public string anchor_mode;
            public BoxRegion[] hitboxes;
            public BoxRegion[] hurtboxes;
            public BoxRegion[] colliders;
        }

        [Serializable]
        private sealed class BoxRegion
        {
            public string name;
            public string kind;
            public int x;
            public int y;
            public int w;
            public int h;
            public string frame;
        }

        private void OnPreprocessTexture()
        {
            var textureImporter = assetImporter as TextureImporter;
            if (textureImporter == null)
            {
                return;
            }

            string basePath = Path.ChangeExtension(assetPath, null);
            string sheetMetaPath = basePath + ".sheet.json";
            string atlasMetaPath = basePath + ".atlas.json";
            string ruleTilePath = basePath + ".ruletile.json";
            string genericAssetPath = basePath + ".asset.json";

            if (!File.Exists(sheetMetaPath) && !File.Exists(atlasMetaPath) &&
                !File.Exists(ruleTilePath) && !File.Exists(genericAssetPath))
            {
                return;
            }

            textureImporter.textureType = TextureImporterType.Sprite;
            textureImporter.filterMode = FilterMode.Point;
            textureImporter.textureCompression = TextureImporterCompression.Uncompressed;
            textureImporter.mipmapEnabled = false;

            if (File.Exists(sheetMetaPath))
            {
                ApplySheetMeta(textureImporter, sheetMetaPath);
            }
        }

        private static void ApplySheetMeta(TextureImporter importer, string sheetMetaPath)
        {
            string raw = File.ReadAllText(sheetMetaPath, Encoding.UTF8);
            var meta = JsonUtility.FromJson<SheetMetaSidecar>(raw);
            if (meta == null || meta.cols <= 0 || meta.rows <= 0 || meta.cell_width <= 0 || meta.cell_height <= 0)
            {
                return;
            }

            importer.spriteImportMode = SpriteImportMode.Multiple;
            // Preserve full sidecar JSON (including hitboxes, hurtboxes, and colliders) on userData
            // so custom gameplay bakers and ScriptableObject builders can query frame collision boxes.
            importer.userData = raw;

            int sheetHeight = meta.rows * meta.cell_height;
            float pivotX = (meta.anchor_x_ratio > 0f && meta.anchor_x_ratio < 1f) ? meta.anchor_x_ratio : 0.5f;
            float pivotY = string.Equals(meta.anchor_mode, "center", StringComparison.OrdinalIgnoreCase)
                ? 0.5f
                : Mathf.Clamp01(meta.bottom_pad_ratio);

            var slices = new SpriteMetaData[meta.cols * meta.rows];
            string stem = Path.GetFileNameWithoutExtension(importer.assetPath);
            int idx = 0;
            for (int row = 0; row < meta.rows; row++)
            {
                for (int col = 0; col < meta.cols; col++)
                {
                    int unityY = sheetHeight - (row + 1) * meta.cell_height;
                    slices[idx++] = new SpriteMetaData
                    {
                        name = $"{stem}_r{row}_c{col:D2}",
                        rect = new Rect(col * meta.cell_width, unityY, meta.cell_width, meta.cell_height),
                        alignment = (int)SpriteAlignment.Custom,
                        pivot = new Vector2(pivotX, pivotY),
                    };
                }
            }
            importer.spritesheet = slices;
        }

        private static void OnPostprocessAllAssets(
            string[] importedAssets,
            string[] deletedAssets,
            string[] movedAssets,
            string[] movedFromAssetPaths)
        {
            foreach (string path in importedAssets)
            {
                if (path.EndsWith(".sheet.json", StringComparison.OrdinalIgnoreCase) ||
                    path.EndsWith(".ruletile.json", StringComparison.OrdinalIgnoreCase) ||
                    path.EndsWith(".asset.json", StringComparison.OrdinalIgnoreCase))
                {
                    string siblingPng = path
                        .Replace(".sheet.json", ".png")
                        .Replace(".ruletile.json", ".png")
                        .Replace(".asset.json", ".png");
                    if (File.Exists(siblingPng))
                    {
                        AssetDatabase.ImportAsset(siblingPng, ImportAssetOptions.ForceUpdate);
                    }
                }
            }
        }
    }

    /// <summary>
    /// Loopback-only HTTP hot-reload bridge listening on http://127.0.0.1:&lt;port&gt;/reload/
    /// and dispatching AssetDatabase.Refresh() safely on the Unity Editor main thread.
    /// </summary>
    [InitializeOnLoad]
    public static class GForgeHotReloadBridge
    {
        private const string PortPrefKey = "GForge.BridgePort";
        private const int DefaultPort = 18743;

        private static HttpListener _listener;
        private static Thread _thread;
        private static int _refreshPending;
        private static volatile bool _running;

        static GForgeHotReloadBridge()
        {
            Start();
            EditorApplication.update += PollRefresh;
            AssemblyReloadEvents.beforeAssemblyReload += Stop;
            EditorApplication.quitting += Stop;
        }

        private static void Start()
        {
            if (_running || !HttpListener.IsSupported)
            {
                return;
            }
            int port = EditorPrefs.GetInt(PortPrefKey, DefaultPort);
            if (port < 1024 || port > 65535)
            {
                port = DefaultPort;
            }
            try
            {
                _listener = new HttpListener();
                _listener.Prefixes.Add($"http://127.0.0.1:{port}/");
                _listener.Start();
                _running = true;
                _thread = new Thread(ListenLoop) { IsBackground = true, Name = "GForgeHotReloadBridge" };
                _thread.Start();
            }
            catch (Exception ex)
            {
                Debug.LogWarning($"[GForge] Loopback hot-reload bridge failed to bind 127.0.0.1:{port}: {ex.Message}");
                Stop();
            }
        }

        private static void Stop()
        {
            _running = false;
            try
            {
                _listener?.Stop();
                _listener?.Close();
            }
            catch (Exception)
            {
                // Ignore shutdown race during domain reload.
            }
            _listener = null;
        }

        private static void ListenLoop()
        {
            while (_running && _listener != null && _listener.IsListening)
            {
                HttpListenerContext ctx;
                try
                {
                    ctx = _listener.GetContext();
                }
                catch (Exception)
                {
                    break;
                }
                HandleRequest(ctx);
            }
        }

        private static void HandleRequest(HttpListenerContext ctx)
        {
            try
            {
                string path = ctx.Request.Url?.AbsolutePath ?? "/";
                if (string.Equals(ctx.Request.HttpMethod, "POST", StringComparison.OrdinalIgnoreCase) &&
                    (path == "/reload" || path == "/reload/"))
                {
                    Interlocked.Exchange(ref _refreshPending, 1);
                    WriteJson(ctx.Response, 200, "{\"status\":\"reloading\",\"engine\":\"unity\"}");
                    return;
                }
                if (string.Equals(ctx.Request.HttpMethod, "GET", StringComparison.OrdinalIgnoreCase) &&
                    path == "/health")
                {
                    WriteJson(ctx.Response, 200, "{\"status\":\"ok\",\"engine\":\"unity\"}");
                    return;
                }
                WriteJson(ctx.Response, 404, "{\"error\":\"not found\"}");
            }
            catch (Exception)
            {
                // Keep bridge loop resilient to malformed client disconnects.
            }
        }

        private static void WriteJson(HttpListenerResponse response, int statusCode, string json)
        {
            byte[] payload = Encoding.UTF8.GetBytes(json);
            response.StatusCode = statusCode;
            response.ContentType = "application/json";
            response.ContentLength64 = payload.Length;
            response.OutputStream.Write(payload, 0, payload.Length);
            response.OutputStream.Close();
        }

        private static void PollRefresh()
        {
            if (Interlocked.Exchange(ref _refreshPending, 0) == 1)
            {
                AssetDatabase.Refresh(ImportAssetOptions.ForceUpdate);
            }
        }
    }
}
#endif
