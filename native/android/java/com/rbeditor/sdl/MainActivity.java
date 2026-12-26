package com.rbeditor.sdl;

import android.content.Intent;
import android.content.SharedPreferences;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.view.View;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;

import java.io.File;

import org.libsdl.app.SDLActivity;

public class MainActivity extends SDLActivity {
    private boolean mStoragePromptChecked = false;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        // 先准备应用外部回退曲库目录（无需存储权限，路径为 Android/data/com.rbeditor.sdl/files/rb）。
        try {
            File ext = getExternalFilesDir(null);
            if (ext != null) {
                new File(ext, "rb").mkdirs();
            }
        } catch (Throwable ignored) {
        }

        super.onCreate(savedInstanceState);
        hideSystemBars();
        // 首次布局 / SDLActivity.onCreate 末尾 setWindowStyle(false) 之后各再应用一次，确保整个应用沉浸式全屏。
        postApplyImmersive(150);
        postApplyImmersive(600);
    }

    @Override
    protected void onResume() {
        super.onResume();
        hideSystemBars();
        postApplyImmersive(300);
        if (mStoragePromptChecked) {
            return;
        }
        // 等 SDL 线程和第一帧就绪后再打开系统权限页，避免从设置页返回时表面尚未创建导致黑屏。
        new Handler(Looper.getMainLooper()).postDelayed(new Runnable() {
            @Override
            public void run() {
                maybeRequestStoragePermission();
            }
        }, 1200);
    }

    private void maybeRequestStoragePermission() {
        if (mStoragePromptChecked) {
            return;
        }
        mStoragePromptChecked = true;
        if (Build.VERSION.SDK_INT < 30) {
            return;
        }
        try {
            if (Environment.isExternalStorageManager()) {
                return;
            }
            SharedPreferences sp = getSharedPreferences("rbeditor", MODE_PRIVATE);
            if (sp.getBoolean("asked_storage", false)) {
                return;
            }
            sp.edit().putBoolean("asked_storage", true).apply();
            Intent i = new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION);
            i.setData(Uri.parse("package:" + getPackageName()));
            startActivity(i);
        } catch (Throwable ignored) {
        }
    }

    @Override
    public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        if (hasFocus) {
            hideSystemBars();
        }
    }

    private final Runnable applyImmersive = new Runnable() {
        @Override
        public void run() {
            hideSystemBars();
        }
    };

    private void postApplyImmersive(long delayMs) {
        try {
            getWindow().getDecorView().postDelayed(applyImmersive, delayMs);
        } catch (Throwable ignored) {
        }
    }

    private void hideSystemBars() {
        try {
            Window w = getWindow();
            w.addFlags(WindowManager.LayoutParams.FLAG_FULLSCREEN);
            w.clearFlags(WindowManager.LayoutParams.FLAG_FORCE_NOT_FULLSCREEN);
            if (Build.VERSION.SDK_INT >= 28) {
                WindowManager.LayoutParams lp = w.getAttributes();
                lp.layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES;
                w.setAttributes(lp);
            }
            if (Build.VERSION.SDK_INT >= 30) {
                w.setDecorFitsSystemWindows(false);
                WindowInsetsController c = w.getInsetsController();
                if (c != null) {
                    c.hide(WindowInsets.Type.statusBars() | WindowInsets.Type.navigationBars() | WindowInsets.Type.systemBars());
                    c.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                }
            } else {
                View d = w.getDecorView();
                d.setSystemUiVisibility(
                        View.SYSTEM_UI_FLAG_FULLSCREEN
                        | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                        | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                        | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                        | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION
                        | View.SYSTEM_UI_FLAG_LAYOUT_STABLE);
            }
        } catch (Throwable ignored) {
        }
    }
}