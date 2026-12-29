// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

#if UNITY_EDITOR
using System;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.IO;
using System.Net;
using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading;
using UnityEditor;
using UnityEditor.U2D.Sprites;
using UnityEngine;

namespace GForge.Editor
{
    /// <summary>
    /// Automatically applies GForge sidecar metadata (*.sheet.json, *.atlas.json, *.ruletile.json,
    /// *.asset.json, *.tmpfont.json) via Unity's ISpriteEditorDataProvider while preserving stable
    /// spriteIDs and respecting artist-configured texture import settings.
    /// </summary>
    public sealed class GForgeAssetPostprocessor : AssetPostprocessor
    {
        private const string ForcePixelSettingsPrefKey = "GForge.ForcePixelImportSettings";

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
            public int[] row_frames;
            public string[] excluded_frames;
            public string filter_mode;
            public string texture_compression;
            public bool override_import_settings;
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

        [Serializable]
        private sealed class RuleTileSidecar
        {
            public int tileWidth;
            public int tileHeight;
            public int atlasWidth;
            public int atlasHeight;
            public int marginPx;
            public int spacingPx;
            public RuleTileSlot[] tiles;
        }

        [Serializable]
        private sealed class RuleTileSlot
        {
            public int bitmask;
            public int col;
            public int row;
            public string label;
            public bool present;
        }

        [Serializable]
        private sealed class MarginsSpec
        {
            public int left;
            public int top;
            public int right;
            public int bottom;
        }

        [Serializable]
        private sealed class GenericAssetSidecar
        {
            public string assetType;
            public MarginsSpec margins;
            public MarginsSpec border;
            public bool overrideImportSettings;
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
            if (!File.Exists(atlasMetaPath) && basePath.EndsWith("_atlas", StringComparison.OrdinalIgnoreCase))
            {
                atlasMetaPath = basePath + ".json";
            }
            string ruleTilePath = basePath + ".ruletile.json";
            string genericAssetPath = basePath + ".asset.json";
            string tmpFontPath = FindSiblingTmpFontPath(basePath);

            bool hasSheet = File.Exists(sheetMetaPath);
            bool hasAtlas = File.Exists(atlasMetaPath);
            bool hasRuleTile = File.Exists(ruleTilePath);
            bool hasGeneric = File.Exists(genericAssetPath);
            bool hasTmpFont = !string.IsNullOrEmpty(tmpFontPath);

            if (!hasSheet && !hasAtlas && !hasRuleTile && !hasGeneric && !hasTmpFont)
            {
                return;
            }

            if (hasTmpFont)
            {
                ApplyTmpFontSidecar(textureImporter, tmpFontPath);
                return;
            }

            if (textureImporter.textureType != TextureImporterType.Sprite)
            {
                textureImporter.textureType = TextureImporterType.Sprite;
            }

            if (EditorPrefs.GetBool(ForcePixelSettingsPrefKey, false))
            {
                textureImporter.filterMode = FilterMode.Point;
                textureImporter.textureCompression = TextureImporterCompression.Uncompressed;
                textureImporter.mipmapEnabled = false;
            }

            if (hasSheet)
            {
                ApplySheetMeta(textureImporter, sheetMetaPath);
            }
            else if (hasAtlas)
            {
                ApplyPackedAtlasMeta(textureImporter, atlasMetaPath);
            }
            else if (hasRuleTile)
            {
                ApplyRuleTileMeta(textureImporter, ruleTilePath);
            }
            else if (hasGeneric)
            {
                ApplyGenericAssetMeta(textureImporter, genericAssetPath);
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

            if (meta.override_import_settings)
            {
                ApplyExplicitFilterCompression(importer, meta.filter_mode, meta.texture_compression);
            }

            importer.spriteImportMode = SpriteImportMode.Multiple;
            importer.userData = raw;

            int sheetHeight = meta.rows * meta.cell_height;
            float pivotX = (meta.anchor_x_ratio > 0f && meta.anchor_x_ratio < 1f) ? meta.anchor_x_ratio : 0.5f;
            float pivotY = string.Equals(meta.anchor_mode, "center", StringComparison.OrdinalIgnoreCase)
                ? 0.5f
                : Mathf.Clamp01(meta.bottom_pad_ratio);

            var rowToAnim = ParseAnimationsMap(raw);
            var excluded = new HashSet<string>(StringComparer.Ordinal);
            if (meta.excluded_frames != null)
            {
                foreach (string key in meta.excluded_frames)
                {
                    if (!string.IsNullOrWhiteSpace(key))
                    {
                        excluded.Add(key.Trim());
                    }
                }
            }

            string stem = Path.GetFileNameWithoutExtension(importer.assetPath);
            var desired = new List<SpriteRect>(meta.cols * meta.rows);
            for (int row = 0; row < meta.rows; row++)
            {
                int rowFrames = meta.cols;
                if (meta.row_frames != null && row < meta.row_frames.Length && meta.row_frames[row] > 0)
                {
                    rowFrames = Mathf.Min(meta.cols, meta.row_frames[row]);
                }
                string animName = rowToAnim.TryGetValue(row, out string mapped) ? mapped : $"row_{row}";
                for (int col = 0; col < rowFrames; col++)
                {
                    if (excluded.Contains($"{row}:{col}"))
                    {
                        continue;
                    }
                    int unityY = sheetHeight - (row + 1) * meta.cell_height;
                    string sliceName = $"{stem}_{animName}_{col:D2}";
                    desired.Add(new SpriteRect
                    {
                        name = sliceName,
                        rect = new Rect(col * meta.cell_width, unityY, meta.cell_width, meta.cell_height),
                        alignment = SpriteAlignment.Custom,
                        pivot = new Vector2(pivotX, pivotY),
                    });
                }
            }

            ApplySpriteRectsPreservingIDs(importer, desired);
        }

        private static void ApplyPackedAtlasMeta(TextureImporter importer, string atlasMetaPath)
        {
            string raw = File.ReadAllText(atlasMetaPath, Encoding.UTF8);
            importer.spriteImportMode = SpriteImportMode.Multiple;
            importer.userData = raw;

            int atlasH = ExtractIntField(raw, "\"size\"", "\"h\"");
            if (atlasH <= 0)
            {
                importer.GetSourceTextureWidthAndHeight(out _, out atlasH);
            }
            if (atlasH <= 0)
            {
                return;
            }

            var desired = ParseAtlasFrames(raw, atlasH);
            if (desired.Count > 0)
            {
                ApplySpriteRectsPreservingIDs(importer, desired);
            }
        }

        private static void ApplyRuleTileMeta(TextureImporter importer, string ruleTilePath)
        {
            string raw = File.ReadAllText(ruleTilePath, Encoding.UTF8);
            var sidecar = JsonUtility.FromJson<RuleTileSidecar>(raw);
            importer.userData = raw;
            if (sidecar == null || sidecar.tileWidth <= 0 || sidecar.tileHeight <= 0 || sidecar.tiles == null || sidecar.tiles.Length == 0)
            {
                return;
            }

            importer.spriteImportMode = SpriteImportMode.Multiple;
            int atlasH = sidecar.atlasHeight;
            if (atlasH <= 0)
            {
                importer.GetSourceTextureWidthAndHeight(out _, out atlasH);
            }
            int stepX = sidecar.tileWidth + sidecar.spacingPx;
            int stepY = sidecar.tileHeight + sidecar.spacingPx;
            string stem = Path.GetFileNameWithoutExtension(importer.assetPath);

            var desired = new List<SpriteRect>(sidecar.tiles.Length);
            foreach (var tile in sidecar.tiles)
            {
                if (!tile.present || tile.col < 0 || tile.row < 0)
                {
                    continue;
                }
                int x = sidecar.marginPx + tile.col * stepX;
                int topY = sidecar.marginPx + tile.row * stepY;
                int unityY = Mathf.Max(0, atlasH - (topY + sidecar.tileHeight));
                string label = string.IsNullOrWhiteSpace(tile.label) ? $"{stem}_mask_{tile.bitmask:D3}" : tile.label;
                desired.Add(new SpriteRect
                {
                    name = label,
                    rect = new Rect(x, unityY, sidecar.tileWidth, sidecar.tileHeight),
                    alignment = SpriteAlignment.Center,
                    pivot = new Vector2(0.5f, 0.5f),
                });
            }
            if (desired.Count > 0)
            {
                ApplySpriteRectsPreservingIDs(importer, desired);
            }
        }

        private static void ApplyGenericAssetMeta(TextureImporter importer, string assetPathJson)
        {
            string raw = File.ReadAllText(assetPathJson, Encoding.UTF8);
            importer.userData = raw;
            var meta = JsonUtility.FromJson<GenericAssetSidecar>(raw);
            if (meta == null)
            {
                return;
            }
            MarginsSpec m = meta.border ?? meta.margins;
            if (m != null && (m.left > 0 || m.top > 0 || m.right > 0 || m.bottom > 0))
            {
                importer.spriteImportMode = SpriteImportMode.Single;
                // Unity Vector4 spriteBorder order: X=left, Y=bottom, Z=right, W=top.
                importer.spriteBorder = new Vector4(m.left, m.bottom, m.right, m.top);
            }
        }

        private static void ApplyTmpFontSidecar(TextureImporter importer, string tmpFontPath)
        {
            string raw = File.ReadAllText(tmpFontPath, Encoding.UTF8);
            importer.userData = raw;
            importer.sRGBTexture = false;
            importer.alphaIsTransparency = true;
            importer.mipmapEnabled = false;
        }

        private static void ApplySpriteRectsPreservingIDs(TextureImporter importer, List<SpriteRect> desired)
        {
            var factories = new SpriteDataProviderFactories();
            factories.Init();
            var dataProvider = factories.GetSpriteEditorDataProviderFromObject(importer);
            if (dataProvider == null)
            {
                Debug.LogWarning($"[GForge] ISpriteEditorDataProvider unavailable for {importer.assetPath}; ensure com.unity.2d.sprite is installed.");
                return;
            }

            dataProvider.InitSpriteEditorDataProvider();
            var existingByName = new Dictionary<string, GUID>(StringComparer.Ordinal);
            var existingRects = dataProvider.GetSpriteRects();
            if (existingRects != null)
            {
                foreach (var rect in existingRects)
                {
                    if (!string.IsNullOrEmpty(rect.name) && !rect.spriteID.Empty())
                    {
                        existingByName[rect.name] = rect.spriteID;
                    }
                }
            }

            for (int i = 0; i < desired.Count; i++)
            {
                var r = desired[i];
                if (existingByName.TryGetValue(r.name, out GUID existingID))
                {
                    r.spriteID = existingID;
                }
                else
                {
                    r.spriteID = ComputeDeterministicGUID($"{importer.assetPath}:{r.name}");
                }
                desired[i] = r;
            }

            dataProvider.SetSpriteRects(desired.ToArray());
            dataProvider.Apply();
        }

        private static GUID ComputeDeterministicGUID(string seed)
        {
            using (var sha = SHA256.Create())
            {
                byte[] hash = sha.ComputeHash(Encoding.UTF8.GetBytes("gforge-unity-spriteid:" + seed));
                var sb = new StringBuilder(32);
                for (int i = 0; i < 16; i++)
                {
                    sb.Append(hash[i].ToString("x2"));
                }
                return new GUID(sb.ToString());
            }
        }

        private static void ApplyExplicitFilterCompression(TextureImporter importer, string filterMode, string compression)
        {
            if (string.Equals(filterMode, "point", StringComparison.OrdinalIgnoreCase))
            {
                importer.filterMode = FilterMode.Point;
            }
            else if (string.Equals(filterMode, "bilinear", StringComparison.OrdinalIgnoreCase))
            {
                importer.filterMode = FilterMode.Bilinear;
            }
            if (string.Equals(compression, "uncompressed", StringComparison.OrdinalIgnoreCase))
            {
                importer.textureCompression = TextureImporterCompression.Uncompressed;
            }
            else if (string.Equals(compression, "normal", StringComparison.OrdinalIgnoreCase))
            {
                importer.textureCompression = TextureImporterCompression.Compressed;
            }
        }

        private static Dictionary<int, string> ParseAnimationsMap(string rawJson)
        {
            var map = new Dictionary<int, string>();
            var block = Regex.Match(rawJson, "\"animations\"\\s*:\\s*\\{(?<body>[^}]*)\\}");
            if (!block.Success)
            {
                return map;
            }
            foreach (Match entry in Regex.Matches(block.Groups["body"].Value, "\"(?<name>[^\"]+)\"\\s*:\\s*(?<row>\\d+)"))
            {
                if (int.TryParse(entry.Groups["row"].Value, out int rowIdx))
                {
                    string animName = entry.Groups["name"].Value;
                    if (!map.TryGetValue(rowIdx, out string existing) || string.CompareOrdinal(animName, existing) < 0)
                    {
                        map[rowIdx] = animName;
                    }
                }
            }
            return map;
        }

        private static List<SpriteRect> ParseAtlasFrames(string rawJson, int atlasHeight)
        {
            var outList = new List<SpriteRect>();
            var framePattern = new Regex(
                "\"(?<name>[^\"]+)\"\\s*:\\s*\\{[^{}]*\"frame\"\\s*:\\s*\\{\\s*\"x\"\\s*:\\s*(?<fx>-?\\d+)\\s*,\\s*\"y\"\\s*:\\s*(?<fy>-?\\d+)\\s*,\\s*\"w\"\\s*:\\s*(?<fw>\\d+)\\s*,\\s*\"h\"\\s*:\\s*(?<fh>\\d+)\\s*\\}[^{}]*(?:\"spriteSourceSize\"\\s*:\\s*\\{\\s*\"x\"\\s*:\\s*(?<sx>-?\\d+)\\s*,\\s*\"y\"\\s*:\\s*(?<sy>-?\\d+)\\s*,\\s*\"w\"\\s*:\\s*(?<sw>\\d+)\\s*,\\s*\"h\"\\s*:\\s*(?<sh>\\d+)\\s*\\}[^{}]*)?(?:\"sourceSize\"\\s*:\\s*\\{\\s*\"w\"\\s*:\\s*(?<srcw>\\d+)\\s*,\\s*\"h\"\\s*:\\s*(?<srch>\\d+)\\s*\\}[^{}]*)?(?:\"pivot\"\\s*:\\s*\\{\\s*\"x\"\\s*:\\s*(?<px>-?[0-9.]+)\\s*,\\s*\"y\"\\s*:\\s*(?<py>-?[0-9.]+)\\s*\\})?",
                RegexOptions.Singleline);
            foreach (Match m in framePattern.Matches(rawJson))
            {
                int fx = int.Parse(m.Groups["fx"].Value);
                int fy = int.Parse(m.Groups["fy"].Value);
                int fw = int.Parse(m.Groups["fw"].Value);
                int fh = int.Parse(m.Groups["fh"].Value);
                if (fw <= 0 || fh <= 0)
                {
                    continue;
                }
                float px = m.Groups["px"].Success ? float.Parse(m.Groups["px"].Value, System.Globalization.CultureInfo.InvariantCulture) : 0.5f;
                float pyTop = m.Groups["py"].Success ? float.Parse(m.Groups["py"].Value, System.Globalization.CultureInfo.InvariantCulture) : 0.5f;
                int sx = m.Groups["sx"].Success ? int.Parse(m.Groups["sx"].Value) : 0;
                int sy = m.Groups["sy"].Success ? int.Parse(m.Groups["sy"].Value) : 0;
                int srcW = m.Groups["srcw"].Success ? int.Parse(m.Groups["srcw"].Value) : fw;
                int srcH = m.Groups["srch"].Success ? int.Parse(m.Groups["srch"].Value) : fh;

                // Trim-compensated Unity bottom-left pivot.
                float unityPivotX = (px * srcW - sx) / fw;
                float unityPivotY = ((sy + fh) - pyTop * srcH) / fh;
                int unityY = Mathf.Max(0, atlasHeight - (fy + fh));

                outList.Add(new SpriteRect
                {
                    name = m.Groups["name"].Value,
                    rect = new Rect(fx, unityY, fw, fh),
                    alignment = SpriteAlignment.Custom,
                    pivot = new Vector2(unityPivotX, unityPivotY),
                });
            }
            return outList;
        }

        private static int ExtractIntField(string rawJson, string sectionKey, string fieldKey)
        {
            int sec = rawJson.IndexOf(sectionKey, StringComparison.Ordinal);
            if (sec < 0)
            {
                return 0;
            }
            var m = Regex.Match(rawJson.Substring(sec, Mathf.Min(256, rawJson.Length - sec)), Regex.Escape(fieldKey) + "\\s*:\\s*(?<v>\\d+)");
            return m.Success && int.TryParse(m.Groups["v"].Value, out int v) ? v : 0;
        }

        private static string FindSiblingTmpFontPath(string basePath)
        {
            string direct = basePath + ".tmpfont.json";
            if (File.Exists(direct))
            {
                return direct;
            }
            if (basePath.EndsWith("_atlas", StringComparison.OrdinalIgnoreCase))
            {
                string stem = basePath.Substring(0, basePath.Length - "_atlas".Length);
                string dir = Path.GetDirectoryName(stem) ?? string.Empty;
                string id = Path.GetFileName(stem);
                string nested = Path.Combine(dir, "unity", id + ".tmpfont.json");
                if (File.Exists(nested))
                {
                    return nested;
                }
            }
            return string.Empty;
        }

        private static void OnPostprocessAllAssets(
            string[] importedAssets,
            string[] deletedAssets,
            string[] movedAssets,
            string[] movedFromAssetPaths)
        {
            foreach (string path in importedAssets)
            {
                string siblingPng = null;
                if (path.EndsWith(".sheet.json", StringComparison.OrdinalIgnoreCase))
                {
                    siblingPng = path.Substring(0, path.Length - ".sheet.json".Length) + ".png";
                }
                else if (path.EndsWith(".atlas.json", StringComparison.OrdinalIgnoreCase))
                {
                    siblingPng = path.Substring(0, path.Length - ".atlas.json".Length) + ".png";
                }
                else if (path.EndsWith("_atlas.json", StringComparison.OrdinalIgnoreCase))
                {
                    siblingPng = path.Substring(0, path.Length - "_atlas.json".Length) + "_atlas.png";
                }
                else if (path.EndsWith(".ruletile.json", StringComparison.OrdinalIgnoreCase))
                {
                    siblingPng = path.Substring(0, path.Length - ".ruletile.json".Length) + ".png";
                }
                else if (path.EndsWith(".asset.json", StringComparison.OrdinalIgnoreCase))
                {
                    siblingPng = path.Substring(0, path.Length - ".asset.json".Length) + ".png";
                }
                else if (path.EndsWith(".tmpfont.json", StringComparison.OrdinalIgnoreCase))
                {
                    string stem = Path.GetFileNameWithoutExtension(path.Substring(0, path.Length - ".tmpfont.json".Length));
                    string parent = Path.GetDirectoryName(path) ?? string.Empty;
                    string candidate = Path.Combine(Path.GetDirectoryName(parent) ?? parent, stem + "_atlas.png").Replace('\\', '/');
                    siblingPng = File.Exists(candidate) ? candidate : path.Substring(0, path.Length - ".tmpfont.json".Length) + "_atlas.png";
                }

                if (!string.IsNullOrEmpty(siblingPng) && File.Exists(siblingPng))
                {
                    AssetDatabase.ImportAsset(siblingPng, ImportAssetOptions.Default);
                }
            }
        }
    }

    /// <summary>
    /// Loopback-only HTTP hot-reload bridge listening on http://127.0.0.1:&lt;port&gt;/reload
    /// and dispatching targeted AssetDatabase.ImportAsset calls safely on the Unity Editor main thread.
    /// </summary>
    [InitializeOnLoad]
    public static class GForgeHotReloadBridge
    {
        private const string PortPrefKey = "GForge.BridgePort";
        private const int DefaultPort = 18743;

        private static HttpListener _listener;
        private static Thread _thread;
        private static int _fullRefreshPending;
        private static readonly ConcurrentQueue<string> PendingArtifacts = new ConcurrentQueue<string>();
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

            var t = _thread;
            _thread = null;
            if (t != null && t.IsAlive && t != Thread.CurrentThread)
            {
                try
                {
                    t.Join(1500);
                }
                catch (Exception)
                {
                    // Ignore thread join interruption during editor shutdown.
                }
            }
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
                    string body = string.Empty;
                    if (ctx.Request.HasEntityBody)
                    {
                        using (var reader = new StreamReader(ctx.Request.InputStream, Encoding.UTF8))
                        {
                            body = reader.ReadToEnd();
                        }
                    }
                    int queued = EnqueueArtifactPaths(body);
                    if (queued == 0)
                    {
                        Interlocked.Exchange(ref _fullRefreshPending, 1);
                    }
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

        private static int EnqueueArtifactPaths(string bodyJson)
        {
            if (string.IsNullOrWhiteSpace(bodyJson))
            {
                return 0;
            }
            var arrMatch = Regex.Match(bodyJson, "\"artifacts\"\\s*:\\s*\\[(?<body>[^\\]]*)\\]");
            if (!arrMatch.Success)
            {
                return 0;
            }
            int count = 0;
            foreach (Match m in Regex.Matches(arrMatch.Groups["body"].Value, "\"(?<p>(?:\\\\.|[^\"\\\\])*)\""))
            {
                string raw = Regex.Unescape(m.Groups["p"].Value).Replace('\\', '/').Trim();
                if (string.IsNullOrEmpty(raw))
                {
                    continue;
                }
                PendingArtifacts.Enqueue(raw);
                count++;
            }
            return count;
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
            bool importedAny = false;
            bool needFallbackRefresh = false;
            string projectRoot = Path.GetFullPath(Path.Combine(Application.dataPath, "..")).Replace('\\', '/').TrimEnd('/');

            while (PendingArtifacts.TryDequeue(out string rawPath))
            {
                string assetRel = ResolveUnityAssetPath(rawPath, projectRoot);
                if (!string.IsNullOrEmpty(assetRel) && File.Exists(Path.Combine(projectRoot, assetRel)))
                {
                    AssetDatabase.ImportAsset(assetRel, ImportAssetOptions.Default);
                    importedAny = true;
                }
                else
                {
                    needFallbackRefresh = true;
                }
            }

            if (Interlocked.Exchange(ref _fullRefreshPending, 0) == 1 || (needFallbackRefresh && !importedAny))
            {
                AssetDatabase.Refresh(ImportAssetOptions.Default);
            }
        }

        private static string ResolveUnityAssetPath(string rawPath, string projectRoot)
        {
            string norm = rawPath.Replace('\\', '/').Trim();
            if (norm.StartsWith("Assets/", StringComparison.OrdinalIgnoreCase))
            {
                return norm;
            }
            int idx = norm.IndexOf("/Assets/", StringComparison.OrdinalIgnoreCase);
            if (idx >= 0)
            {
                return norm.Substring(idx + 1);
            }
            if (norm.StartsWith(projectRoot + "/Assets/", StringComparison.OrdinalIgnoreCase))
            {
                return norm.Substring(projectRoot.Length + 1);
            }
            return string.Empty;
        }
    }
}
#endif
