@echo off
call "D:\Software\IDE\Visual_Studio\IDE\Enterprise\VC\Auxiliary\Build\vcvars64.bat" >nul
set "PATH=G:\Agents\file-hasher\bench\oht-cmp\toolchain\llvm\clang+llvm-23.1.3-x86_64-pc-windows-msvc\bin;G:\Agents\file-hasher\bench\oht-cmp\toolchain\nasm\nasm-2.16.03;D:\Software\IDE\Visual_Studio\IDE\Enterprise\Common7\IDE\CommonExtensions\Microsoft\CMake\Ninja;%PATH%"
cd /d "%TEMP%\oht-bench"
cmake --build --preset x64 --target HashEngineBenchmark -- -j 8
