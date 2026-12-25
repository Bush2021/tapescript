// A shell extension that keeps whoever loads it waiting for 15 seconds, as
// one does whose own program doesn't answer. It logs the process and thread.
#include <windows.h>
#include <stdio.h>
static void logline(const char *what) {
    char path[MAX_PATH], exe[MAX_PATH], line[600];
    GetTempPathA(MAX_PATH, path); lstrcatA(path, "hang.log");
    GetModuleFileNameA(NULL, exe, MAX_PATH);
    int n = wsprintfA(line, "%s in %s thread %lu\r\n", what, exe, GetCurrentThreadId());
    HANDLE f = CreateFileA(path, FILE_APPEND_DATA, FILE_SHARE_READ | FILE_SHARE_WRITE, NULL, OPEN_ALWAYS, 0, NULL);
    DWORD w; WriteFile(f, line, n, &w, NULL); CloseHandle(f);
}
__declspec(dllexport) HRESULT WINAPI DllGetClassObject(REFCLSID c, REFIID i, void **out) {
    *out = NULL;
    logline("asked");
    Sleep(15000);
    logline("answered");
    return CLASS_E_CLASSNOTAVAILABLE;
}
__declspec(dllexport) HRESULT WINAPI DllCanUnloadNow(void) { return S_FALSE; }
