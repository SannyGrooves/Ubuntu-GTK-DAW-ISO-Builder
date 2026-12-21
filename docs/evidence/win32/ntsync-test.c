#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <errno.h>
#include <pthread.h>
#include <unistd.h>
#include <time.h>
#include <stdint.h>
#include <sys/ioctl.h>
/* From the kernel's include/uapi/linux/ntsync.h (v7.0) */
struct sem{uint32_t count,max;}; struct mtx{uint32_t owner,count;}; struct ev{uint32_t manual,signaled;};
struct wait{uint64_t timeout,objs;uint32_t count,index,flags,owner,alert,pad;};
#define CREATE_SEM _IOW('N',0x80,struct sem)
#define WAIT_ANY _IOWR('N',0x82,struct wait)
#define WAIT_ALL _IOWR('N',0x83,struct wait)
#define CREATE_MUTEX _IOW('N',0x84,struct mtx)
#define CREATE_EVENT _IOW('N',0x87,struct ev)
#define EVENT_SET _IOR('N',0x88,uint32_t)
static int dev,e; static int bad;
static void t(const char*n,int ok){printf("NTSYNC %s %s\n",ok?"ok":"FAIL",n);bad|=!ok;}
static int w(unsigned long rq,int*fd,int n,long ms,uint32_t*ix){struct timespec s;clock_gettime(CLOCK_MONOTONIC,&s);struct wait a={0};a.timeout=s.tv_sec*1000000000ull+s.tv_nsec+ms*1000000ull;a.objs=(uintptr_t)fd;a.count=n;a.owner=7;int r=ioctl(dev,rq,&a);*ix=a.index;return r<0?-errno:0;}
static void*th(void*x){uint32_t p;usleep(200000);ioctl(e,EVENT_SET,&p);return 0;}
int main(){uint32_t ix;dev=open("/dev/ntsync",O_RDWR);t("open /dev/ntsync as uid of an ordinary user",dev>=0&&getuid()!=0);if(dev<0)return 1;
struct sem s={1,2};int sf=ioctl(dev,CREATE_SEM,&s);struct mtx m={0,0};int mf=ioctl(dev,CREATE_MUTEX,&m);struct ev v={0,0};e=ioctl(dev,CREATE_EVENT,&v);
t("create semaphore, mutex, event",sf>=0&&mf>=0&&e>=0);int two[2]={e,sf};
t("wait-any takes the ready semaphore",w(WAIT_ANY,two,2,1000,&ix)==0&&ix==1);
t("wait on an unset event times out",w(WAIT_ANY,&e,1,50,&ix)==-ETIMEDOUT);
pthread_t p;pthread_create(&p,0,th,0);int all[2]={e,mf};t("wait-all wakes when another thread sets the event",w(WAIT_ALL,all,2,30000,&ix)==0);pthread_join(p,0);return bad;}
